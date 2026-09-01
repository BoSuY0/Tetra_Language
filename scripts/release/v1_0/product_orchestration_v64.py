#!/usr/bin/env python3
"""Publish V64 with coherent V1-042 private evidence ownership."""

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
from typing import Any, Callable


class ValidationFailure(RuntimeError):
    """The V64 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V63_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v63.py"
V63_POINTER = "docs/contracts/release/v1-authority-manifest.v63.json"
V63_POINTER_SHA256 = (
    "064dfedcd3ac54ec1495aeaa2fabf5a12f5c5e86cb45b3857c09f2ca6b1e3534"
)
TASK_ID = "V1-042"
SOURCE_PHASE = "V1-042#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER_ID = "V1-042.implementation_producer.0"
EVIDENCE_PRODUCER_ID = "V1-042.producer.0"
PUBLIC_REPORT_PATH = "reports/v1_0/kernel/memrt-binding.json"
PRIVATE_REPORT_PATH = "reports/v1_0/kernel/memrt-teardown-private.json"
NEGATIVE_ROWS = (
    "Reject a V1-042 implementation-producer edge for the evidence-only "
    "private teardown report.",
    "Reject promotion of either kernel memrt evidence report into the "
    "implementation phase.",
)
SUCCESSOR_PATH = (
    "docs/architecture/kernel_memrt_private_evidence_producer_successor_v1.md"
)
EXPECTED_EXPANDED_CASE_COUNT = 28699
EXPECTED_TASK_CASE_COUNT = 275
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v64"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v64"


def _load_v63_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v63_for_v64", V63_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V63 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V63 = _load_v63_module()
_BASE = _V63._BASE
_PHASE_PROJECTION = _V63._PHASE_PROJECTION
_DIGESTS = _V63._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v64.json",
    "docs/contracts/release/v1-roadmap-task-io.v64.json",
    "docs/contracts/release/v1-external-capabilities.v63.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v63.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v64.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v64.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v66.json",
    "docs/contracts/release/v1-roadmap-coverage.v64.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v63.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v64.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v63.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v62.json",
    (
        "docs/plans/2026-08-13-tetra-v1-product-orchestration-v64-"
        "v1-042-private-evidence-producer-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v64.json",
    "docs/contracts/release/v1-authority-manifest.v64.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V63_POINTER,
    "scripts/release/v1_0/product_orchestration_v63.py",
    "scripts/release/v1_0/validate-v1-roadmap-v63.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v63_shared_digest_cascade_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v64.py",
    "scripts/release/v1_0/validate-v1-roadmap-v64.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v64_v1_042_private_evidence_producer_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v64-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V63.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V63._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V63._load(root, relative)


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
        ("product-orchestration-v63", "product-orchestration-v64"),
        ("tetra.v1.roadmap.task-graph.v63", "tetra.v1.roadmap.task-graph.v64"),
        ("tetra.v1.roadmap.task-io.v63", "tetra.v1.roadmap.task-io.v64"),
        ("tetra.v1.external-capabilities.v62", "tetra.v1.external-capabilities.v63"),
        (
            "tetra.v1.roadmap.evidence-contracts.v62",
            "tetra.v1.roadmap.evidence-contracts.v63",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v63",
            "tetra.v1.roadmap.proof-registry.v64",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v63",
            "tetra.v1.roadmap.proof-case-manifest.v64",
        ),
        ("tetra.v1.roadmap.proof-cases.v63", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v65", "tetra.v1.invalidation-graph.v66"),
        ("tetra.v1.roadmap.coverage.v63", "tetra.v1.roadmap.coverage.v64"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v62",
            "tetra.v1.roadmap.local-output-contract-catalog.v63",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v62",
            "tetra.v1.roadmap.output-content-registry.v63",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v61",
            "tetra.v1.roadmap.generation-closure.v62",
        ),
        ("tetra.v1.authority-manifest.v63", "tetra.v1.authority-manifest.v64"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str = TASK_ID) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any]) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == TASK_ID
    )


def _evidence_contract(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == TASK_ID)


def _declared_output_claim(proof: dict[str, Any], locator: str) -> dict[str, Any]:
    return next(
        row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
        and row["output_locator_ids"] == [locator]
    )


def _artifact_requirement(evidence: dict[str, Any], locator: str) -> dict[str, Any]:
    return next(
        row
        for row in evidence["task_specific_requirements"]
        if row["artifact_validators"]
        and row["artifact_validators"][0]["locator"] == locator
    )


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V64 invalidation source is absent")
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


def _validate_runner_ownership(generation: dict[str, Any]) -> None:
    wk02 = next(
        row
        for row in generation["task_io"]["bootstrap_tasks"]
        if row["task_id"] == "WK-EXE-02"
    )
    owned = {
        row["locator"]
        for row in wk02["paths"]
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
                f"{task['task_id']} V64 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V64 product runner owner path drifted"
            )


def _repair_v1_042_private_evidence_producer(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {row["locator"]: row for row in task["command_output_edges"]}
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    for locator in (PUBLIC_REPORT_PATH, PRIVATE_REPORT_PATH):
        path = paths.get(locator)
        catalog_row = catalog.get(locator)
        if (
            path is None
            or path.get("availability_phase") != "evidence"
            or path.get("consumption_phase") != "evidence"
            or path.get("access") != "write"
            or path.get("output_owner") != TASK_ID
            or catalog_row is None
            or catalog_row.get("availability_phase") != "evidence"
        ):
            raise ValidationFailure(f"V63 V1-042 evidence boundary drifted: {locator}")
    if (
        edges[PUBLIC_REPORT_PATH]["producer_command_id"] != EVIDENCE_PRODUCER_ID
        or edges[PRIVATE_REPORT_PATH]["producer_command_id"]
        != IMPLEMENTATION_PRODUCER_ID
    ):
        raise ValidationFailure("V63 V1-042 private-report contradiction is absent")
    edges[PRIVATE_REPORT_PATH]["producer_command_id"] = EVIDENCE_PRODUCER_ID

    evidence = _evidence_contract(generation["evidence"])
    for negative in NEGATIVE_ROWS:
        if negative in task["negative_tests"] or negative in evidence["negative_tests"]:
            raise ValidationFailure("V63 already carries the V64 producer negative")
        task["negative_tests"].append(negative)
        evidence["negative_tests"].append(negative)

    proof = _proof_contract(generation["proof_modules"])
    public_claim = _declared_output_claim(proof, PUBLIC_REPORT_PATH)
    private_claim = _declared_output_claim(proof, PRIVATE_REPORT_PATH)
    if (
        public_claim["producer_command_ids"] != [EVIDENCE_PRODUCER_ID]
        or public_claim["predicate_parameters"]["producer_command_id"]
        != EVIDENCE_PRODUCER_ID
        or private_claim["producer_command_ids"] != [IMPLEMENTATION_PRODUCER_ID]
        or private_claim["predicate_parameters"]["producer_command_id"]
        != IMPLEMENTATION_PRODUCER_ID
    ):
        raise ValidationFailure("V63 V1-042 report proof ownership drifted")
    private_claim["producer_command_ids"] = [EVIDENCE_PRODUCER_ID]
    private_claim["predicate_parameters"]["producer_command_id"] = (
        EVIDENCE_PRODUCER_ID
    )
    claims = [
        row for row in proof["done_claims"] if row["claim_kind"] == "DECLARED_OUTPUT"
    ]
    aggregate = next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    )
    aggregate["producer_command_ids"] = sorted(
        {
            command
            for claim in claims
            for command in claim["producer_command_ids"]
        },
        key=str.encode,
    )
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        (claim["claim_id"] for claim in claims), key=str.encode
    )

    requirement = _artifact_requirement(evidence, PRIVATE_REPORT_PATH)
    if (
        requirement["ordered_command_ids"] != [IMPLEMENTATION_PRODUCER_ID]
        or requirement["pass_predicate"]["predicate_parameters"][
            "producer_command_id"
        ]
        != IMPLEMENTATION_PRODUCER_ID
    ):
        raise ValidationFailure("V63 V1-042 private evidence requirement drifted")
    requirement["ordered_command_ids"] = [EVIDENCE_PRODUCER_ID]
    parameters = copy.deepcopy(private_claim["predicate_parameters"])
    requirement["pass_predicate"]["predicate_parameters"] = parameters
    parameter_sha = hashlib.sha256(_json_bytes(parameters, canonical=True)).hexdigest()
    requirement["artifact_validators"][0]["predicate_parameters_sha256"] = (
        parameter_sha
    )
    dispatch_artifact = next(
        row
        for row in evidence["validator_dispatch"]["artifact_contracts"]
        if row["locator"] == PRIVATE_REPORT_PATH
    )
    dispatch_artifact["predicate_parameters_sha256"] = parameter_sha


def _proof_cases_for_v1_023i(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    return {
        "schema": SCOPED_SCHEMA,
        "product_task_count": 1,
        "bootstrap_task_count": 0,
        "unified_task_count": 1,
        "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v64",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V63.load_generation(root)
    _V63.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v64"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v64",
        "task_io": "tetra.v1.roadmap.task-io.v64",
        "capabilities": "tetra.v1.external-capabilities.v63",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v63",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v64",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v64",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v63"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v64",
        })
    _repair_v1_042_private_evidence_producer(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V64 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v66",
        "generation": "product-orchestration-v64",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_042_PRIVATE_EVIDENCE_PRODUCER_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042_PRIVATE_EVIDENCE_PRODUCER_MISMATCH",
            "observed_failure_code": (
                "V1_042_PRIVATE_REPORT_IMPLEMENTATION_OUTPUT_NOT_WRITABLE"
            ),
            "mismatched_task_id": TASK_ID,
            "superseded_command_id": IMPLEMENTATION_PRODUCER_ID,
            "active_command_id": EVIDENCE_PRODUCER_ID,
            "mismatched_output_locators": [PRIVATE_REPORT_PATH],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": [OUTPUT_ORDER[1], OUTPUT_ORDER[3], OUTPUT_ORDER[4]],
            "repaired_contract_fields": [
                "private_report_command_output_edge",
                "private_report_done_claim",
                "private_report_evidence_requirement",
                "aggregate_producer_closure",
                "implementation_phase_boundary_negatives",
            ],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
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


def _run_inherited_validation(check: Callable[[], None]) -> None:
    try:
        check()
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error


def _validate_proof_digests(generation: dict[str, Any]) -> None:
    _run_inherited_validation(lambda: _V63._validate_proof_digests(generation))
    task_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    if (
        generation["proof_cases"]["expanded_case_count"]
        != EXPECTED_EXPANDED_CASE_COUNT
        or len(task_manifest["cases"]) != EXPECTED_TASK_CASE_COUNT
    ):
        raise ValidationFailure("V64 proof-case cardinality drifted")


def _validate_scoped_registry(generation: dict[str, Any]) -> None:
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        generation["proof_cases"].get("schema") != GLOBAL_SCHEMA
        or scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v64"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V64 scoped V1-023I registry drifted")
    task = _io_task(generation["task_io"], "V1-023I")
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (SCOPED_PROOF_CASES_PATH, GLOBAL_PROOF_CASES_PATH):
        row = paths.get(locator)
        if (
            row is None
            or row["access"] != "read"
            or row["producer"] != "authority-baseline"
            or row.get("output_owner") is not None
        ):
            raise ValidationFailure(f"V64 proof input binding drifted: {locator}")
    domain = next(
        row for row in task["commands"] if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = domain["argv"].index("--proof-cases") + 1
    if domain["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V64 V1-023I command lost scoped registry")


def _validate_repair(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {
        row["locator"]: row["producer_command_id"]
        for row in task["command_output_edges"]
    }
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    for locator in (PUBLIC_REPORT_PATH, PRIVATE_REPORT_PATH):
        if (
            paths[locator]["availability_phase"] != "evidence"
            or paths[locator]["consumption_phase"] != "evidence"
            or paths[locator]["access"] != "write"
            or paths[locator]["output_owner"] != TASK_ID
            or edges[locator] != EVIDENCE_PRODUCER_ID
            or catalog[locator]["availability_phase"] != "evidence"
        ):
            raise ValidationFailure(f"V64 evidence producer boundary drifted: {locator}")
    evidence = _evidence_contract(generation["evidence"])
    if any(
        negative not in task["negative_tests"]
        or negative not in evidence["negative_tests"]
        for negative in NEGATIVE_ROWS
    ):
        raise ValidationFailure("V64 producer-boundary negative closure drifted")
    proof = _proof_contract(generation["proof_modules"])
    for locator in (PUBLIC_REPORT_PATH, PRIVATE_REPORT_PATH):
        claim = _declared_output_claim(proof, locator)
        requirement = _artifact_requirement(evidence, locator)
        if (
            claim["producer_command_ids"] != [EVIDENCE_PRODUCER_ID]
            or claim["predicate_parameters"]["producer_command_id"]
            != EVIDENCE_PRODUCER_ID
            or requirement["ordered_command_ids"] != [EVIDENCE_PRODUCER_ID]
            or requirement["pass_predicate"]["predicate_parameters"][
                "producer_command_id"
            ]
            != EVIDENCE_PRODUCER_ID
        ):
            raise ValidationFailure(f"V64 report proof ownership drifted: {locator}")
    aggregate = next(
        row for row in proof["done_claims"] if row["claim_kind"] == "TASK_AGGREGATE"
    )
    expected_producers = sorted(
        {
            command
            for claim in proof["done_claims"]
            if claim["claim_kind"] == "DECLARED_OUTPUT"
            for command in claim["producer_command_ids"]
        },
        key=str.encode,
    )
    if aggregate["producer_command_ids"] != expected_producers:
        raise ValidationFailure("V64 aggregate producer closure drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V63_POINTER).read_bytes()).hexdigest() != V63_POINTER_SHA256:
        raise ValidationFailure("immutable Product V63 predecessor drift")
    if generation.get("generation") != "product-orchestration-v64":
        raise ValidationFailure("V64 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v64",
        "task_io": "tetra.v1.roadmap.task-io.v64",
        "capabilities": "tetra.v1.external-capabilities.v63",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v63",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v64",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v64",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v63"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V64 {key} schema mismatch")
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V64 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V64 proof-reference closure mismatch: "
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
                f"{evidence['task_id']} V64 evidence proof hash mismatch"
            )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V63 authority locator remains: " + ", ".join(stale)
        )
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_repair(generation)
    _run_inherited_validation(lambda: _V63._validate_affected_tasks(generation))
    _run_inherited_validation(
        lambda: _V63._V62._validate_v1_042_contract(generation)
    )

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v66"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "V1_042_PRIVATE_EVIDENCE_PRODUCER_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason") != "V1_042_PRIVATE_EVIDENCE_PRODUCER_MISMATCH"
        or successor.get("observed_failure_code")
        != "V1_042_PRIVATE_REPORT_IMPLEMENTATION_OUTPUT_NOT_WRITABLE"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("superseded_command_id") != IMPLEMENTATION_PRODUCER_ID
        or successor.get("active_command_id") != EVIDENCE_PRODUCER_ID
        or successor.get("mismatched_output_locators") != [PRIVATE_REPORT_PATH]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V64 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V64 invalidated retained phase {retained}")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"])
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_042_expanded_proof_case_count": proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V64 V1-042 private evidence repair\n\n"
        "V64 preserves immutable V63, bootstrap trust, and every completed "
        "implementation outside the V1-042 descendant closure. V63 keeps the "
        "private teardown report evidence-only but binds it to the "
        "implementation producer, so the live controller rejects V1-042 before "
        "staging. V64 rebinds only that report to the evidence producer, keeps "
        "both reports evidence-only, recomputes every dependent proof and "
        "evidence digest, and invalidates exactly from `V1-042#implementation`. "
        "No report promotion, compatibility producer, evidence restamp, private "
        "content disclosure, or external publication is admitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v64",
        "generation": "product-orchestration-v64",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v63",
        "generation": "product-orchestration-v64",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"])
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
        "schema": "tetra.v1.roadmap.generation-closure.v62",
        "generation": "product-orchestration-v64",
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
        b"tetra-product-orchestration-v64\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": [SOURCE_PHASE],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v64",
        "manifest_version": 64,
        "generation": "product-orchestration-v64",
        "active": True,
        "predecessor": {
            "path": V63_POINTER,
            "sha256": V63_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V64 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V64 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V64 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V64 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V63._matches_output(path, expected)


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
                "authoritative V64 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V64 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v64-stage-", dir=root))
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
                "published V64 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V64 V1-042 private evidence renderer"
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
        print(f"product-orchestration-v64: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
