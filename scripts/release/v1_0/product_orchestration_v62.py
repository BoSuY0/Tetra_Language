#!/usr/bin/env python3
"""Publish V62 with the current V1-042 binding contracts."""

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
    """The V62 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V61_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v61.py"
V61_POINTER = "docs/contracts/release/v1-authority-manifest.v61.json"
V61_POINTER_SHA256 = (
    "723c707f6c518d2ea3920187a1e416482928bc475cb43ad08fe27cc2ecd4eae2"
)
TASK_ID = "V1-042"
SOURCE_PHASE = "V1-042#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
EXPECTED_EXPANDED_CASE_COUNT = 28639
EXPECTED_TASK_CASE_COUNT = 272
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v62"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v62"
SUCCESSOR_PATH = (
    "docs/architecture/kernel_memrt_binding_authority_successor_v1.md"
)
ISLAND_CONTRACT_PATH = "docs/architecture/island_runtime_v1.md"
ZERO_TEST_NEGATIVE = (
    "Do not accept a focused or integration gate that executes zero owned "
    "V1-042 tests."
)
STALE_ISLAND_CONTRACT = (
    "Map exact REQUEST (65,536 x 64), ISLAND (65,536 x 64) and RUNTIME "
    "(5 x 64) owner arenas;"
)
CURRENT_ISLAND_CONTRACT = (
    "Map exact REQUEST (65,536 x 64), ISLAND (a 4,096-byte header plus "
    "65,536 x 128 rows in an 8,388,608-byte row extent and one "
    "8,392,704-byte dedicated mapping) and RUNTIME (5 x 64) owner arenas;"
)
STALE_LIFECYCLE_CONTRACT = (
    "Implement one linker-emitted lifecycle capsule for both sealed profiles: "
    "immutable ProfileV1 256, AuthorityV1 256 and StorageV1 788,416 in one "
    "dedicated 790,528-byte RW/NX zero-fill extent."
)
CURRENT_LIFECYCLE_CONTRACT = (
    "Implement the linker-emitted split lifecycle objects for both sealed "
    "profiles exactly as TD-003-RTM requires: the 256-byte ProfileV1 and "
    "512-byte configuration-v3 are separate RData records; AuthorityV1 256 "
    "and mutable-v2 192 occupy one 4,096-byte control page; the 1,344-byte "
    "logical evidence object occupies one 4,096-byte evidence page; and the "
    "525,376-byte logical plan occupies one 528,384-byte PlanV5 extent. The "
    "three NOBITS objects total 527,168 logical bytes and 536,576 page bytes. "
    "The superseded StorageV1 and 790,528-byte monolith are forbidden."
)


def _load_v61_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v61_for_v62", V61_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V61 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V61 = _load_v61_module()
_BASE = _V61._BASE
_PHASE_PROJECTION = _V61._PHASE_PROJECTION
_DIGESTS = _V61._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v62.json",
    "docs/contracts/release/v1-roadmap-task-io.v62.json",
    "docs/contracts/release/v1-external-capabilities.v61.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v61.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v62.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v62.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v64.json",
    "docs/contracts/release/v1-roadmap-coverage.v62.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v61.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v62.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v61.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v60.json",
    (
        "docs/plans/2026-08-13-tetra-v1-product-orchestration-v62-"
        "v1-042-contract-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v62.json",
    "docs/contracts/release/v1-authority-manifest.v62.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V61_POINTER,
    "scripts/release/v1_0/product_orchestration_v61.py",
    "scripts/release/v1_0/validate-v1-roadmap-v61.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v61_v1_024_cli_regression_ownership_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v62.py",
    "scripts/release/v1_0/validate-v1-roadmap-v62.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v62_v1_042_contract_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v62-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V61.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V61._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v61", "product-orchestration-v62"),
        ("tetra.v1.roadmap.task-graph.v61", "tetra.v1.roadmap.task-graph.v62"),
        ("tetra.v1.roadmap.task-io.v61", "tetra.v1.roadmap.task-io.v62"),
        ("tetra.v1.external-capabilities.v60", "tetra.v1.external-capabilities.v61"),
        (
            "tetra.v1.roadmap.evidence-contracts.v60",
            "tetra.v1.roadmap.evidence-contracts.v61",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v61",
            "tetra.v1.roadmap.proof-registry.v62",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v61",
            "tetra.v1.roadmap.proof-case-manifest.v62",
        ),
        ("tetra.v1.roadmap.proof-cases.v61", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v63", "tetra.v1.invalidation-graph.v64"),
        ("tetra.v1.roadmap.coverage.v61", "tetra.v1.roadmap.coverage.v62"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v60",
            "tetra.v1.roadmap.local-output-contract-catalog.v61",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v60",
            "tetra.v1.roadmap.output-content-registry.v61",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v59",
            "tetra.v1.roadmap.generation-closure.v60",
        ),
        ("tetra.v1.authority-manifest.v61", "tetra.v1.authority-manifest.v62"),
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
        raise ValidationFailure("V62 invalidation source is absent")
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


def _authority_read_path(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "kind": "file",
        "role": "existing_read",
        "scope": "exact",
        "access": "read",
        "producer": "authority-baseline",
        "baseline_producer": "authority-baseline",
        "output_owner": None,
        "producer_closure": ["authority-baseline"],
        "baseline_state": "must_exist",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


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


def _repair_v1_042_contract(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"])
    detail = graph["authored_task_detail"]
    implementation = detail["implement"][2]
    if STALE_ISLAND_CONTRACT not in implementation:
        raise ValidationFailure("V61 stale V1-042 Island contract is absent")
    if STALE_LIFECYCLE_CONTRACT not in implementation:
        raise ValidationFailure("V61 stale V1-042 lifecycle contract is absent")
    implementation = implementation.replace(
        STALE_ISLAND_CONTRACT, CURRENT_ISLAND_CONTRACT
    )
    implementation = implementation.replace(
        STALE_LIFECYCLE_CONTRACT, CURRENT_LIFECYCLE_CONTRACT
    )
    detail["implement"][2] = implementation

    if "TD-004-I" in graph["decisions"]:
        raise ValidationFailure("V61 already binds V1-042 to TD-004-I")
    graph["decisions"].insert(graph["decisions"].index("TD-004") + 1, "TD-004-I")

    authored = "E:" + ISLAND_CONTRACT_PATH
    if authored in detail["files"]:
        raise ValidationFailure("V61 already declares the Island contract input")
    marker = "E:docs/architecture/memory_language_api_v1.md"
    detail["files"].insert(detail["files"].index(marker) + 1, authored)

    old_forbidden = detail["forbidden"]
    if ZERO_TEST_NEGATIVE in old_forbidden:
        raise ValidationFailure("V61 already rejects V1-042 zero-test gates")
    detail["forbidden"] = old_forbidden + " " + ZERO_TEST_NEGATIVE

    task = _io_task(generation["task_io"])
    if any(row["locator"] == ISLAND_CONTRACT_PATH for row in task["paths"]):
        raise ValidationFailure("V61 already binds the Island contract path")
    task["paths"].append(_authority_read_path(ISLAND_CONTRACT_PATH))
    task["paths"].sort(key=lambda row: row["locator"].encode())
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V61 V1-042 primary negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]

    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    for claim in proof["done_claims"]:
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
    first_rule = proof["forbidden_rules"][0]
    if first_rule["summary"] != old_forbidden:
        raise ValidationFailure("V61 V1-042 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U02-INPUT"
    )
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    _V61._V60._V59._V58._V57._V56._V55._V54._regenerate_family_cases(
        TASK_ID, family, manifest, read_inputs
    )

    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    if not evidence["negative_tests"] or evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V61 V1-042 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]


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
        "generation": "product-orchestration-v62",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V61.load_generation(root)
    _V61.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v62"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v62",
        "task_io": "tetra.v1.roadmap.task-io.v62",
        "capabilities": "tetra.v1.external-capabilities.v61",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v61",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v62",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v62",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v61"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v62",
        })
    _repair_v1_042_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V62 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v64",
        "generation": "product-orchestration-v62",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_042_CURRENT_BINDING_CONTRACT_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042_AUTHORED_CONTRACTS_SUPERSEDED",
            "observed_failure_code": "TASK_ARCHITECTURE_CONTRACT_MISMATCH",
            "mismatched_task_id": TASK_ID,
            "decision_successor_path": SUCCESSOR_PATH,
            "active_decision_ids": ["TD-003-RTM", "TD-004-I"],
            "added_input_locators": [ISLAND_CONTRACT_PATH],
            "repaired_authority_locators": [OUTPUT_ORDER[0], OUTPUT_ORDER[1]],
            "repaired_contract_fields": [
                "island_owner_layout",
                "lifecycle_object_layout",
                "zero_test_gate_negative",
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
        "scoped_proof_cases": _load(root, SCOPED_PROOF_CASES_PATH),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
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
        raise ValidationFailure("V62 proof/case task closure mismatch")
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
            raise ValidationFailure(f"{task_id} V62 proof digest closure mismatch")
        total += len(manifest["cases"])
    if (
        total != EXPECTED_EXPANDED_CASE_COUNT
        or generation["proof_cases"]["expanded_case_count"] != total
        or len(cases[TASK_ID]["cases"]) != EXPECTED_TASK_CASE_COUNT
    ):
        raise ValidationFailure(
            f"V62 expanded proof-case count is {total}, "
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
        raise ValidationFailure("V62 complete mutation registry identity drifted")
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v62"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
        or len(_json_bytes(scoped))
        >= _V61._V60._V59._V58.DEFAULT_CANONICAL_LIMIT
        or len(_json_bytes(generation["proof_cases"]))
        <= _V61._V60._V59._V58.DEFAULT_CANONICAL_LIMIT
    ):
        raise ValidationFailure("V62 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V62 proof input binding drifted: {locator}")
    domain = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = domain["argv"].index("--proof-cases") + 1
    if domain["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V62 V1-023I domain command lost scoped registry")


def _validate_v1_042_contract(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"])
    detail = graph["authored_task_detail"]
    implementation = detail["implement"][2]
    required = (
        "8,388,608-byte row extent",
        "8,392,704-byte dedicated mapping",
        "527,168 logical bytes",
        "536,576 page bytes",
        "4,096-byte control page",
        "4,096-byte evidence page",
        "528,384-byte PlanV5 extent",
    )
    if (
        "TD-004-I" not in graph["decisions"]
        or any(phrase not in implementation for phrase in required)
        or STALE_ISLAND_CONTRACT in implementation
        or STALE_LIFECYCLE_CONTRACT in implementation
        or detail["files"].count("E:" + ISLAND_CONTRACT_PATH) != 1
        or ZERO_TEST_NEGATIVE not in detail["forbidden"]
    ):
        raise ValidationFailure("V62 V1-042 authored contract drifted")

    task = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    if paths.get(ISLAND_CONTRACT_PATH) != _authority_read_path(ISLAND_CONTRACT_PATH):
        raise ValidationFailure("V62 Island architecture input binding drifted")
    if not task["negative_tests"] or task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V62 V1-042 zero-test negative drifted")
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    if any(
        claim.get("input_locator_ids") != read_inputs
        for claim in proof["done_claims"]
    ):
        raise ValidationFailure("V62 V1-042 proof input closure drifted")
    first_rule = proof["forbidden_rules"][0]
    if first_rule["summary"] != detail["forbidden"]:
        raise ValidationFailure("V62 V1-042 proof negative drifted")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U02-INPUT"
    )
    if family["selector_ids"] != read_inputs:
        raise ValidationFailure("V62 V1-042 mutation input closure drifted")
    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    if evidence["negative_tests"] != task["negative_tests"]:
        raise ValidationFailure("V62 V1-042 evidence negative closure drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V61_POINTER).read_bytes()).hexdigest() != V61_POINTER_SHA256:
        raise ValidationFailure("immutable Product V61 predecessor drift")
    if generation.get("generation") != "product-orchestration-v62":
        raise ValidationFailure("V62 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v62",
        "task_io": "tetra.v1.roadmap.task-io.v62",
        "capabilities": "tetra.v1.external-capabilities.v61",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v61",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v62",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v62",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v61"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V62 {key} schema mismatch")
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V62 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V62 proof-reference closure mismatch: "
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
                f"{evidence['task_id']} V62 evidence proof hash mismatch"
            )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V61 authority locator remains: " + ", ".join(stale)
        )
    _validate_runner_ownership(generation)
    _V61._V60._V59._V58._V57._V56._V55._V54._validate_v1_023a_contract(
        generation
    )
    _V61._V60._V59._V58._V57._V56._V55._validate_v1_023i_gate(
        generation
    )
    _validate_scoped_registry(generation)
    _V61._validate_cli_ownership(generation)
    _V61._V60._validate_example_ownership(generation)
    _validate_v1_042_contract(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v64"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "V1_042_CURRENT_BINDING_CONTRACT_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason") != "V1_042_AUTHORED_CONTRACTS_SUPERSEDED"
        or successor.get("observed_failure_code")
        != "TASK_ARCHITECTURE_CONTRACT_MISMATCH"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("active_decision_ids") != ["TD-003-RTM", "TD-004-I"]
        or successor.get("added_input_locators") != [ISLAND_CONTRACT_PATH]
        or successor.get("repaired_authority_locators")
        != [OUTPUT_ORDER[0], OUTPUT_ORDER[1]]
        or successor.get("repaired_contract_fields")
        != [
            "island_owner_layout",
            "lifecycle_object_layout",
            "zero_test_gate_negative",
        ]
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V62 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-024#implementation",
        "V1-025#implementation",
        "V1-041#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V62 invalidated retained phase {retained}")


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
        "v1_042_expanded_proof_case_count": task_proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "added_input_locator_count": 1,
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V62 V1-042 contract successor\n\n"
        "V62 preserves immutable V61 and every accepted predecessor. It binds "
        "V1-042 to TD-004-I and the exact Island architecture input, replaces "
        "the stale 64-byte Island row and monolithic lifecycle clauses with "
        "the active contracts, and rejects a zero-test proof gate. It "
        "recomputes all dependent proof and evidence authority and invalidates "
        "exactly from `V1-042#implementation`. It adds no compatibility "
        "fallback, fabricated evidence, or publication.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v62",
        "generation": "product-orchestration-v62",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v61",
        "generation": "product-orchestration-v62",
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
        "schema": "tetra.v1.roadmap.generation-closure.v60",
        "generation": "product-orchestration-v62",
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
        b"tetra-product-orchestration-v62\0"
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
        "schema": "tetra.v1.authority-manifest.v62",
        "manifest_version": 62,
        "generation": "product-orchestration-v62",
        "active": True,
        "predecessor": {
            "path": V61_POINTER,
            "sha256": V61_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V62 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V62 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V62 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V62 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V61._matches_output(path, expected)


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
                "authoritative V62 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V62 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v62-stage-", dir=root))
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
                "published V62 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V62 V1-042 contract renderer"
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
        print(f"product-orchestration-v62: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
