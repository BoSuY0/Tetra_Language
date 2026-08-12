#!/usr/bin/env python3
"""Publish V56 with bounded V1-023I domain proof authority."""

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
    """The V56 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V55_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v55.py"
V55_POINTER = "docs/contracts/release/v1-authority-manifest.v55.json"
V55_POINTER_SHA256 = (
    "ec9dc1972ba88dfe29ff8d3052decd38f0c055f38fa18b8ec83b92f98c44e41b"
)
TASK_ID = "V1-023I"
SOURCE_PHASE = "V1-023I#evidence"
NEXT_READY_PHASE = SOURCE_PHASE
DOMAIN_COMMAND_ID = "V1-023I.domain_validator.0"
MUTATION_COMMAND_ID = "V1-023I.mutation_runner.0"
DEFAULT_CANONICAL_LIMIT = 16 * 1024 * 1024
EXPECTED_EXPANDED_CASE_COUNT = 28612
SUCCESSOR_PATH = "docs/architecture/memory_domain_proof_scope_successor_v1.md"
NEGATIVE_ROW = (
    "Reject a V1-023I domain validator bound to an authority registry above "
    "the frozen default canonical JSON limit; the scoped registry must contain "
    "exactly V1-023I while mutation execution retains the complete registry."
)


def _load_v55_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v55_for_v56", V55_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V55 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V55 = _load_v55_module()
_BASE = _V55._BASE
_PHASE_PROJECTION = _V55._PHASE_PROJECTION
_DIGESTS = _V55._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v56.json",
    "docs/contracts/release/v1-roadmap-task-io.v56.json",
    "docs/contracts/release/v1-external-capabilities.v55.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v55.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v56.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v56.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v58.json",
    "docs/contracts/release/v1-roadmap-coverage.v56.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v55.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v56.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v55.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v54.json",
    (
        "docs/plans/2026-08-12-tetra-v1-product-orchestration-v56-"
        "v1-023i-domain-proof-scope.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v56.json",
    "docs/contracts/release/v1-authority-manifest.v56.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V55_POINTER,
    "scripts/release/v1_0/product_orchestration_v55.py",
    "scripts/release/v1_0/validate-v1-roadmap-v55.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v55_v1_023i_owner_fixture_gate_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v56.py",
    "scripts/release/v1_0/validate-v1-roadmap-v56.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v56_v1_023i_proof_scope_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v56-transaction.json"
_PATH_REPLACEMENTS = {
    old: new
    for old, new in zip(_V55.OUTPUT_ORDER[:13], OUTPUT_ORDER[:13], strict=True)
}
_PATH_REPLACEMENTS[_V55.ACTIVE_POINTER] = ACTIVE_POINTER


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V55._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v55", "product-orchestration-v56"),
        ("tetra.v1.roadmap.task-graph.v55", "tetra.v1.roadmap.task-graph.v56"),
        ("tetra.v1.roadmap.task-io.v55", "tetra.v1.roadmap.task-io.v56"),
        ("tetra.v1.external-capabilities.v54", "tetra.v1.external-capabilities.v55"),
        (
            "tetra.v1.roadmap.evidence-contracts.v54",
            "tetra.v1.roadmap.evidence-contracts.v55",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v55",
            "tetra.v1.roadmap.proof-registry.v56",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v55",
            "tetra.v1.roadmap.proof-case-manifest.v56",
        ),
        ("tetra.v1.invalidation-graph.v57", "tetra.v1.invalidation-graph.v58"),
        ("tetra.v1.roadmap.coverage.v55", "tetra.v1.roadmap.coverage.v56"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v54",
            "tetra.v1.roadmap.local-output-contract-catalog.v55",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v54",
            "tetra.v1.roadmap.output-content-registry.v55",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v53",
            "tetra.v1.roadmap.generation-closure.v54",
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
        raise ValidationFailure("V56 invalidation source is absent")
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
        "consumption_phase": "evidence",
    }


def _proof_cases_for_task(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    return {
        "schema": "tetra.v1.roadmap.proof-case-manifest.v56",
        "product_task_count": 1,
        "bootstrap_task_count": 0,
        "unified_task_count": 1,
        "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v56",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _repair_domain_proof_scope(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    if any(row["locator"] == SCOPED_PROOF_CASES_PATH for row in task["paths"]):
        raise ValidationFailure("V55 already contains the V1-023I scoped proof input")
    task["paths"].append(_authority_read_path(SCOPED_PROOF_CASES_PATH))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))

    domain = next(
        row for row in task["commands"] if row["id"] == DOMAIN_COMMAND_ID
    )
    index = domain["argv"].index("--proof-cases") + 1
    if domain["argv"][index] != GLOBAL_PROOF_CASES_PATH:
        raise ValidationFailure("V55 V1-023I domain proof input drifted")
    domain["argv"][index] = SCOPED_PROOF_CASES_PATH
    mutation = next(
        row for row in task["commands"] if row["id"] == MUTATION_COMMAND_ID
    )
    if mutation["argv"] != _mutation_argv(TASK_ID):
        raise ValidationFailure("V55 V1-023I mutation proof authority drifted")
    if NEGATIVE_ROW not in task["negative_tests"]:
        task["negative_tests"].append(NEGATIVE_ROW)

    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U02-INPUT"
    )
    if SCOPED_PROOF_CASES_PATH in family["selector_ids"]:
        raise ValidationFailure("V55 already mutates the scoped proof input")
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    selectors = sorted(
        [*family["selector_ids"], SCOPED_PROOF_CASES_PATH], key=str.encode
    )
    _V55._V54._regenerate_family_cases(TASK_ID, family, manifest, selectors)

    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    scoped_sentence = (
        " The independent domain validator must consume the exact bounded "
        "V1-023I proof-case registry while the mutation runner continues to "
        "consume the complete proof-case registry."
    )
    if scoped_sentence.strip() in detail["implement"][6]:
        raise ValidationFailure("V55 already contains the proof-scope contract")
    detail["implement"][6] += scoped_sentence
    detail["forbidden"] += (
        " Do not weaken the canonical JSON ceiling or scope mutation execution "
        "to the domain-only registry."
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
        raise ValidationFailure("V56 proof/case task closure mismatch")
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
            raise ValidationFailure(f"{task_id} V56 proof digest closure mismatch")
        total += len(manifest["cases"])
    if (
        total != EXPECTED_EXPANDED_CASE_COUNT
        or generation["proof_cases"]["expanded_case_count"] != total
    ):
        raise ValidationFailure(
            f"V56 expanded proof-case count is {total}, "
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


def _validate_domain_proof_scope(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    if paths.get(SCOPED_PROOF_CASES_PATH) != _authority_read_path(
        SCOPED_PROOF_CASES_PATH
    ):
        raise ValidationFailure("V56 scoped proof-case input binding drifted")
    global_row = paths.get(GLOBAL_PROOF_CASES_PATH)
    if (
        global_row is None
        or global_row["access"] != "read"
        or global_row["producer"] != "authority-baseline"
        or global_row.get("output_owner") is not None
    ):
        raise ValidationFailure("V56 complete proof-case input binding drifted")
    domain = next(
        row for row in task["commands"] if row["id"] == DOMAIN_COMMAND_ID
    )
    domain_index = domain["argv"].index("--proof-cases") + 1
    if domain["argv"][domain_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V56 domain validator is not proof-scoped")
    mutation = next(
        row for row in task["commands"] if row["id"] == MUTATION_COMMAND_ID
    )
    if mutation["argv"] != _mutation_argv(TASK_ID):
        raise ValidationFailure("V56 mutation runner lost complete proof authority")
    if NEGATIVE_ROW not in task["negative_tests"]:
        raise ValidationFailure("V56 proof-scope negative row is absent")
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if (
        "bounded V1-023I proof-case registry" not in detail["implement"][6]
        or "Do not weaken the canonical JSON ceiling" not in detail["forbidden"]
    ):
        raise ValidationFailure("V56 proof-scope architecture text drifted")

    scoped = generation["scoped_proof_cases"]
    global_cases = generation["proof_cases"]
    expected = next(
        row for row in global_cases["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    if (
        scoped.get("schema") != "tetra.v1.roadmap.proof-case-manifest.v56"
        or scoped.get("generation") != "product-orchestration-v56"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
        or len(_json_bytes(scoped)) >= DEFAULT_CANONICAL_LIMIT
        or len(_json_bytes(global_cases)) <= DEFAULT_CANONICAL_LIMIT
    ):
        raise ValidationFailure("V56 scoped proof-case registry is not exact and bounded")
    for other in generation["task_io"]["tasks"]:
        if other["task_id"] == TASK_ID:
            continue
        if any(row["locator"] == SCOPED_PROOF_CASES_PATH for row in other["paths"]):
            raise ValidationFailure("V56 scoped proof-case registry leaked to another task")


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V55.load_generation(root)
    _V55.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v56"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v56",
        "generation": "product-orchestration-v56",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v56",
        "generation": "product-orchestration-v56",
    })
    generation["capabilities"].update({
        "schema": "tetra.v1.external-capabilities.v55",
        "generation": "product-orchestration-v56",
    })
    generation["evidence"].update({
        "schema": "tetra.v1.roadmap.evidence-contracts.v55",
        "generation": "product-orchestration-v56",
    })
    generation["proof_modules"].update({
        "schema": "tetra.v1.roadmap.proof-registry.v56",
        "generation": "product-orchestration-v56",
    })
    generation["proof_cases"].update({
        "schema": "tetra.v1.roadmap.proof-case-manifest.v56",
        "generation": "product-orchestration-v56",
    })
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v56",
        "generation": "product-orchestration-v56",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v55",
        "generation": "product-orchestration-v56",
    })
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V56 versioned selector refresh is incomplete")
    _repair_domain_proof_scope(generation)
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_task(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v58",
        "generation": "product-orchestration-v56",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_023I_DOMAIN_PROOF_SCOPE_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_023I_DOMAIN_PROOF_REGISTRY_EXCEEDS_DEFAULT_CANONICAL_LIMIT",
            "observed_failure_code": (
                "TASK_DOMAIN_RULE_REJECTED_CANONICAL_JSON_EXCEEDS_16777216"
            ),
            "mismatched_task_id": TASK_ID,
            "mismatched_command_ids": [DOMAIN_COMMAND_ID],
            "assigned_authority_locators": [SCOPED_PROOF_CASES_PATH],
            "retained_authority_locators": [GLOBAL_PROOF_CASES_PATH],
            "repaired_contract_fields": [
                "domain_validator_proof_case_scope",
                "bounded_domain_proof_registry",
                "complete_mutation_proof_registry_retention",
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


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V55_POINTER).read_bytes()).hexdigest() != V55_POINTER_SHA256:
        raise ValidationFailure("immutable Product V55 predecessor drift")
    if generation.get("generation") != "product-orchestration-v56":
        raise ValidationFailure("V56 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v56",
        "task_io": "tetra.v1.roadmap.task-io.v56",
        "capabilities": "tetra.v1.external-capabilities.v55",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v55",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v56",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v56",
        "coverage": "tetra.v1.roadmap.coverage.v56",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v55"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V56 {key} schema mismatch")
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V56 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V56 proof-reference closure mismatch: "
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
                f"{evidence['task_id']} V56 evidence dispatch proof hash mismatch"
            )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure("stale V55 authority locator remains: " + ", ".join(stale))
    _validate_runner_ownership(generation)
    _V55._V54._validate_v1_023a_contract(generation)
    _V55._V54._V53._validate_focused_test_ownership(generation)
    _V55._V54._V53._V52._validate_repair(generation)
    _V55._V54._V53._V52._V51._V50._V49._V48._validate_v1_041v_runtime_harness(
        root, generation
    )
    _V55._validate_v1_023i_gate(generation)
    _validate_domain_proof_scope(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v58"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "V1_023I_DOMAIN_PROOF_SCOPE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_023I_DOMAIN_PROOF_REGISTRY_EXCEEDS_DEFAULT_CANONICAL_LIMIT"
        or successor.get("observed_failure_code")
        != "TASK_DOMAIN_RULE_REJECTED_CANONICAL_JSON_EXCEEDS_16777216"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("mismatched_command_ids") != [DOMAIN_COMMAND_ID]
        or successor.get("assigned_authority_locators")
        != [SCOPED_PROOF_CASES_PATH]
        or successor.get("retained_authority_locators")
        != [GLOBAL_PROOF_CASES_PATH]
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V56 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation", "V1-023B#implementation",
        "V1-023A#implementation", "V1-022#implementation",
        "V1-041#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V56 invalidated retained phase {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V55_POINTER).read_bytes()).hexdigest() != V55_POINTER_SHA256:
        raise ValidationFailure("immutable Product V55 predecessor drift")
    _V55.validate_generation(root, _V55.load_generation(root))


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    scoped_count = generation["scoped_proof_cases"]["expanded_case_count"]
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            "CAP-A8-QEMU-11-0-2-TCG-V1",
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            "CAP-A11-N100-HEADED-V1",
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_023i_scoped_proof_case_count": scoped_count,
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V56 V1-023I domain proof scope\n\n"
        "V56 preserves immutable V55, bootstrap trust and every verified "
        "implementation receipt. V55 passes the 58,181,088-byte complete "
        "proof-case registry to a domain validator with a frozen 16,777,216-byte "
        "default canonical JSON ceiling, so the exact evidence command rejects "
        "before selecting V1-023I. V56 generates one exact bounded V1-023I "
        "proof-case registry for domain validation and retains the complete "
        "registry for all mutation cases. It refreshes every selector and "
        "dependent proof digest and invalidates exactly the descendants of "
        "`V1-023I#evidence`. It does not weaken a parser limit, omit mutation "
        "authority, restamp evidence, simulate validation or publish anything.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v56",
        "generation": "product-orchestration-v56",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v55",
        "generation": "product-orchestration-v56",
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
        "schema": "tetra.v1.roadmap.generation-closure.v54",
        "generation": "product-orchestration-v56",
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
        b"tetra-product-orchestration-v56\0"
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
        "schema": "tetra.v1.authority-manifest.v56",
        "manifest_version": 56,
        "generation": "product-orchestration-v56",
        "active": True,
        "predecessor": {
            "path": V55_POINTER,
            "sha256": V55_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V56 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V56 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V56 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V56 active manifest is not canonical JSON")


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
                "authoritative V56 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V56 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v56-stage-", dir=root))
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
            raise ValidationFailure("published V56 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V56 V1-023I proof-scope renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v56: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
