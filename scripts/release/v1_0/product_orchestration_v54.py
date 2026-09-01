#!/usr/bin/env python3
"""Publish V54 with a coherent V1-023A contract-validation runner."""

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
import struct
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V54 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V53_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v53.py"
V53_POINTER = "docs/contracts/release/v1-authority-manifest.v53.json"
V53_POINTER_SHA256 = (
    "e1400fafe1c66eb0e873f47c22893d130f1015fbb2eaff0fcbddb616418c1bed"
)
TASK_ID = "V1-023A"
SOURCE_PHASE = "V1-023A#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
IMPLEMENTATION_PRODUCER_ID = "V1-023A.implementation_producer.0"
INTEGRATION_COMMAND_ID = "V1-023A.integration.0"
VALIDATOR_DIR = "compiler/cmd/validate-memory-report"
VALIDATOR_OUTPUTS = (
    "compiler/cmd/validate-memory-report/main.go",
    "compiler/cmd/validate-memory-report/memory_runtime_v2_contracts_test.go",
)
NEGATIVE_ROWS = (
    "Reject a V1-023A integration runner that lacks the exact --contracts-only "
    "evidence-envelope and generated-contract validation ABI.",
    "Reject superseded monolithic 788,416-byte storage, a six-slot domain move, "
    "or a 24-byte move entry in the frozen v3 provider.",
)
SUCCESSOR_PATH = "docs/architecture/memrt_v2_contract_runner_successor_v1.md"


def _load_v53_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v53_for_v54", V53_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V53 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V53 = _load_v53_module()
_BASE = _V53._BASE
_PHASE_PROJECTION = _V53._PHASE_PROJECTION
_DIGESTS = _V53._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v54.json",
    "docs/contracts/release/v1-roadmap-task-io.v54.json",
    "docs/contracts/release/v1-external-capabilities.v53.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v53.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v54.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v54.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v54.json",
    "docs/contracts/release/v1-roadmap-coverage.v54.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v53.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v54.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v53.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v52.json",
    "docs/plans/2026-08-10-tetra-v1-product-orchestration-v54-v1-023a-contract-runner.md",
    "docs/contracts/release/v1-authority-manifest.v54.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V53_POINTER,
    "scripts/release/v1_0/product_orchestration_v53.py",
    "scripts/release/v1_0/validate-v1-roadmap-v53.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v53_v1_023a_focused_test_ownership_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v54.py",
    "scripts/release/v1_0/validate-v1-roadmap-v54.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v54_v1_023a_contract_runner_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v54-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V53.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V53._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v53", "product-orchestration-v54"),
        ("tetra.v1.roadmap.task-graph.v53", "tetra.v1.roadmap.task-graph.v54"),
        ("tetra.v1.roadmap.task-io.v53", "tetra.v1.roadmap.task-io.v54"),
        ("tetra.v1.external-capabilities.v52", "tetra.v1.external-capabilities.v53"),
        (
            "tetra.v1.roadmap.evidence-contracts.v52",
            "tetra.v1.roadmap.evidence-contracts.v53",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v53",
            "tetra.v1.roadmap.proof-registry.v54",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v53",
            "tetra.v1.roadmap.proof-case-manifest.v54",
        ),
        ("tetra.v1.invalidation-graph.v55", "tetra.v1.invalidation-graph.v56"),
        ("tetra.v1.roadmap.coverage.v53", "tetra.v1.roadmap.coverage.v54"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v52",
            "tetra.v1.roadmap.local-output-contract-catalog.v53",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v52",
            "tetra.v1.roadmap.output-content-registry.v53",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v51",
            "tetra.v1.roadmap.generation-closure.v52",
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
        raise ValidationFailure("V54 invalidation source is absent")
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
            raise ValidationFailure(
                f"{task['task_id']} active mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} product runner owner path drifted"
            )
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


def _repair_v1_023a_contract(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"])
    detail = graph["authored_task_detail"]
    implementation = detail["implement"][2]
    stale_layout = (
        "Generate the 256-byte immutable link profile, 256-byte lifecycle "
        "authority, 788,416-byte static storage, exact state/writer/generation "
        "enums, standalone/combined profile masks, bootstrap identity, immutable "
        "512-byte MemrtTeardownConfigurationV3, exact 4,104-row/525,376-byte "
        "MemoryTeardownPlanV5 in a 528,384-byte extent, 128-byte freeze-plan "
        "receipt, 832-byte freeze set, 384-byte external plan and 192-byte "
        "terminal-proof layouts."
    )
    current_layout = (
        "Generate the exact 256-byte immutable lifecycle profile and 512-byte "
        "MemrtTeardownConfigurationV3 in RData, plus three page-disjoint "
        "zero-filled RW/NX NOBITS objects with a 527,168-byte combined logical "
        "extent and 536,576-byte combined page extent: a 4,096-byte control "
        "page containing the 256-byte lifecycle authority and 192-byte mutable "
        "manifest area, a 4,096-byte evidence page containing the 128-byte "
        "freeze-plan receipt, 832-byte freeze set and 384-byte external plan "
        "in a 1,344-byte logical extent, and a 528,384-byte PlanV5 extent with "
        "the exact 4,104-row/525,376-byte logical plan. Generate exact "
        "state/writer/generation enums, standalone/combined profile masks, "
        "bootstrap identity and the 192-byte terminal-proof layout."
    )
    if stale_layout not in implementation:
        raise ValidationFailure("V53 superseded V1-023A lifecycle layout is absent")
    detail["implement"][2] = implementation.replace(stale_layout, current_layout)
    old_forbidden = "accept an old seven-argument domain move"
    new_forbidden = "accept the old six-slot domain move or 24-byte move entry"
    if old_forbidden not in detail["forbidden"]:
        raise ValidationFailure("V53 stale V1-023A domain-move negative is absent")
    detail["forbidden"] = detail["forbidden"].replace(
        old_forbidden, new_forbidden
    )

    authored = detail["files"]
    authored_rows = (
        "E:" + VALIDATOR_OUTPUTS[0],
        "N:" + VALIDATOR_OUTPUTS[1],
    )
    if any(row in authored for row in authored_rows):
        raise ValidationFailure("V53 already assigns the V1-023A contract runner")
    marker = "E:compiler/internal/runtimeabi/memory_runtime_v2.go"
    marker_index = authored.index(marker)
    authored[marker_index:marker_index] = list(authored_rows)

    task = _io_task(generation["task_io"])
    existing = {row["locator"] for row in task["paths"]}
    if any(locator in existing for locator in VALIDATOR_OUTPUTS):
        raise ValidationFailure("V53 already owns an exact contract-runner output")
    recursive = next(row for row in task["paths"] if row["locator"] == VALIDATOR_DIR)
    if (
        recursive["access"] != "read"
        or recursive.get("output_owner") is not None
        or recursive["scope"] != "recursive"
    ):
        raise ValidationFailure("V53 validator read boundary drifted")
    task["paths"].extend((
        _existing_file_output(VALIDATOR_OUTPUTS[0]),
        _new_file_output(VALIDATOR_OUTPUTS[1]),
    ))
    task["paths"].sort(key=lambda row: row["locator"].encode())
    task["command_output_edges"].extend(
        _output_edge(locator) for locator in VALIDATOR_OUTPUTS
    )
    task["command_output_edges"].sort(
        key=lambda row: row["locator"].encode()
    )
    task["declared_output_locators"] = sorted(
        [*task["declared_output_locators"], *VALIDATOR_OUTPUTS],
        key=str.encode,
    )
    semantic_requirements = [
        row for row in task["evidence_requirements"]
        if not row.startswith("Exact declared output ")
    ]
    task["evidence_requirements"] = [
        f"Exact declared output {locator} is valid and producer-bound."
        for locator in task["declared_output_locators"]
    ] + semantic_requirements
    task["negative_tests"] = [
        row.replace(old_forbidden, new_forbidden)
        for row in task["negative_tests"]
    ]
    for negative in NEGATIVE_ROWS:
        if negative not in task["negative_tests"]:
            task["negative_tests"].append(negative)

    integration = next(
        row for row in task["commands"] if row["id"] == INTEGRATION_COMMAND_ID
    )
    if integration.get("argv") != [
        "go", "run", "-buildvcs=false", "./compiler/cmd/validate-memory-report",
        "--contracts-only", "--report", "${TETRA_REPORT}/memrt-v2-contracts.json",
    ]:
        raise ValidationFailure("V53 V1-023A contracts-only runner ABI drifted")

    later = _io_task(generation["task_io"], "V1-025")
    later_path = next(
        row for row in later["paths"] if row["locator"] == VALIDATOR_DIR
    )
    if later_path["producer_closure"] != ["authority-baseline", "V1-025"]:
        raise ValidationFailure("V53 V1-025 validator producer closure drifted")
    later_path["producer_closure"] = [
        "authority-baseline", TASK_ID, "V1-025"
    ]

    rows = generation["local_output_catalog"]["rows"]
    if any(
        row["task_id"] == TASK_ID and row["locator"] in VALIDATOR_OUTPUTS
        for row in rows
    ):
        raise ValidationFailure("V53 already catalogs a V1-023A contract runner")


def _regenerate_family_cases(
    task_id: str,
    family: dict[str, Any],
    manifest: dict[str, Any],
    selectors: list[str],
) -> None:
    templates: dict[str, dict[str, Any]] = {}
    for row in manifest["cases"]:
        if row["source_id"] == family["family_id"]:
            templates.setdefault(row["mutation_operator_id"], row)
    operator_ids = {
        row["mutation_operator_id"] for row in family["operator_bindings"]
    }
    if set(templates) != operator_ids:
        raise ValidationFailure(
            f"{task_id} {family['family_id']} operator templates are incomplete"
        )
    family["selector_ids"] = list(selectors)
    family["expected_expanded_case_count"] = (
        len(selectors) * len(family["operator_bindings"])
    )
    retained = [
        row for row in manifest["cases"]
        if row["source_id"] != family["family_id"]
    ]
    expanded: list[dict[str, Any]] = []
    index = 0
    for selector in selectors:
        selector_sha = hashlib.sha256(selector.encode("utf-8")).hexdigest()
        for binding in family["operator_bindings"]:
            index += 1
            row = copy.deepcopy(templates[binding["mutation_operator_id"]])
            row.update({
                "case_id": (
                    f"{task_id}.{family['family_id']}.{index:06d}.{selector_sha}"
                ),
                "task_id": task_id,
                "selector_id": selector,
                "selector_sha256": selector_sha,
                "mutation_operator_id": binding["mutation_operator_id"],
                "mutation_parameters": copy.deepcopy(binding["mutation_parameters"]),
                "fault_point_id": binding["fault_point_id"],
                "expected_exit_class": binding["expected_exit_class"],
                "expected_exit_code": binding["expected_exit_code"],
                "expected_diagnostic_code": binding["expected_diagnostic_code"],
                "expected_verdict": binding["expected_verdict"],
                "rollback_profile_id": binding["rollback_profile_id"],
            })
            expanded.append(row)
    manifest["cases"] = sorted(
        [*retained, *expanded], key=lambda row: row["case_id"].encode()
    )


def _repair_v1_023a_proof_output_closure(generation: dict[str, Any]) -> None:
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
    expected_missing = [
        VALIDATOR_OUTPUTS[0],
        VALIDATOR_OUTPUTS[1],
        *_V53.TEST_PATHS,
    ]
    if sorted(missing, key=str.encode) != sorted(expected_missing, key=str.encode):
        raise ValidationFailure(
            "V53 V1-023A missing output-proof closure is not exact"
        )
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
        row for row in proof["done_claims"]
        if row["claim_kind"] == "TASK_AGGREGATE"
    ))
    aggregate["output_locator_ids"] = copy.deepcopy(outputs)
    aggregate["producer_command_ids"] = sorted(set(
        command for row in claims for command in row["producer_command_ids"]
    ))
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        row["claim_id"] for row in claims
    )
    first_rule = proof["forbidden_rules"][0]
    forbidden = _graph_task(generation["task_graph"])[
        "authored_task_detail"
    ]["forbidden"]
    first_rule["summary"] = forbidden
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        forbidden.encode("utf-8")
    ).hexdigest()
    proof["done_claims"] = [*claims, aggregate]

    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _regenerate_family_cases(TASK_ID, family, manifest, outputs)
    for case in manifest["cases"]:
        case["evidence_output_locator_ids"] = copy.deepcopy(outputs)
    for case in proof["domain_failure_cases"]:
        case["evidence_output_locator_ids"] = copy.deepcopy(outputs)

    task["evidence_requirements"] = [
        *(row["summary"] for row in claims),
        aggregate["summary"],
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
                "validator_command_id": "V1-023A.domain_validator.0",
            }
        requirement.update({
            "id": f"V1-023A.claim-validator.{index}",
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
        "id": f"V1-023A.claim-validator.{len(claims)}",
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
        *(row["claim_id"] for row in claims),
        aggregate["claim_id"],
    ]
    evidence["evidence_requirements"] = copy.deepcopy(
        task["evidence_requirements"]
    )
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = copy.deepcopy(
        evidence["claim_ids"]
    )


def _refresh_local_output_catalog(generation: dict[str, Any]) -> None:
    task_io = generation["task_io"]
    tasks = [*task_io["bootstrap_tasks"], *task_io["tasks"]]
    task_order = {
        task["task_id"]: index for index, task in enumerate(tasks)
    }
    rows: list[dict[str, Any]] = []
    for task in tasks:
        for path in task["paths"]:
            if (
                path.get("output_owner") != task["task_id"]
                or path.get("kind") == "external"
            ):
                continue
            rows.append({
                "task_id": task["task_id"],
                "locator": path["locator"],
                "locator_kind": (
                    "LOCAL_TREE"
                    if path["kind"] == "directory"
                    else "LOCAL_FILE"
                ),
                "content_contract_kind": (
                    "TREE" if path["kind"] == "directory" else "BYTES"
                ),
                "schema_id": None,
                "availability_phase": path["availability_phase"],
            })
    rows.sort(key=lambda row: (
        task_order[row["task_id"]], row["locator"].encode("utf-8")
    ))
    topology = [f"{row['task_id']}|{row['locator']}" for row in rows]
    preimage = bytearray(b"tetra.v1.roadmap.output-topology.v1\0")
    preimage.extend(struct.pack(">I", len(topology)))
    for item in topology:
        encoded = item.encode("utf-8")
        preimage.extend(struct.pack(">I", len(encoded)))
        preimage.extend(encoded)
    counts: dict[str, int] = {}
    for row in rows:
        kind = row["content_contract_kind"]
        counts[kind] = counts.get(kind, 0) + 1
    generation["local_output_catalog"].update({
        "rows": rows,
        "local_output_count": len(rows),
        "contract_kind_counts": counts,
        "local_output_topology_sha256": hashlib.sha256(preimage).hexdigest(),
    })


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
        raise ValidationFailure("V54 proof/case task closure mismatch")
    total = 0
    for task_id, proof in proofs.items():
        manifest = cases[task_id]
        case_digest = _DIGESTS._case_manifest_digest(manifest)
        projected = copy.deepcopy(proof)
        contract_digest = projected.pop("proof_contract_sha256")
        expected_contract = _DIGESTS._task_digest(
            b"tetra.v1.roadmap.task-proof-contract.v1\0",
            task_id,
            projected,
        )
        if (
            manifest["expanded_case_count"] != len(manifest["cases"])
            or manifest["expanded_case_manifest_sha256"] != case_digest
            or proof["expanded_case_count"] != len(manifest["cases"])
            or proof["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != expected_contract
        ):
            raise ValidationFailure(f"{task_id} V54 proof digest closure mismatch")
        total += len(manifest["cases"])
    expected_total = 28591 + 3 * (len(VALIDATOR_OUTPUTS) + len(_V53.TEST_PATHS))
    if (
        total != expected_total
        or generation["proof_cases"]["expanded_case_count"] != total
    ):
        raise ValidationFailure(
            f"V54 expanded proof-case count is {total}, want {expected_total}"
        )


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V53.load_generation(root)
    _V53.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v54"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v54",
        "generation": "product-orchestration-v54",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v54",
        "generation": "product-orchestration-v54",
    })
    generation["capabilities"].update({
        "schema": "tetra.v1.external-capabilities.v53",
        "generation": "product-orchestration-v54",
    })
    generation["evidence"].update({
        "schema": "tetra.v1.roadmap.evidence-contracts.v53",
        "generation": "product-orchestration-v54",
    })
    generation["proof_modules"].update({
        "schema": "tetra.v1.roadmap.proof-registry.v54",
        "generation": "product-orchestration-v54",
    })
    generation["proof_cases"].update({
        "schema": "tetra.v1.roadmap.proof-case-manifest.v54",
        "generation": "product-orchestration-v54",
    })
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v54",
        "generation": "product-orchestration-v54",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v53",
        "generation": "product-orchestration-v54",
    })
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V54 versioned selector refresh is incomplete")
    _repair_v1_023a_contract(generation)
    _repair_v1_023a_proof_output_closure(generation)
    _refresh_local_output_catalog(generation)
    _BASE._recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v56",
        "generation": "product-orchestration-v54",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_023A_CONTRACT_RUNNER_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_023A_CONTRACT_RUNNER_AND_LAYOUT_AUTHORITY_CONFLICT",
            "observed_failure_code": "V1_023A_CONTRACTS_ONLY_RUNNER_UNOWNED",
            "mismatched_task_id": TASK_ID,
            "mismatched_command_ids": [INTEGRATION_COMMAND_ID],
            "assigned_output_locators": list(VALIDATOR_OUTPUTS),
            "repaired_contract_fields": [
                "lifecycle_storage_layout",
                "domain_move_stale_abi_negative",
                "contracts_only_runner_ownership",
                "V1-025.validator.producer_closure",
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


def _validate_v1_023a_contract(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    implementation = detail["implement"][2]
    if "788,416-byte static storage" in implementation:
        raise ValidationFailure("V54 retains superseded monolithic lifecycle storage")
    for phrase in (
        "527,168-byte combined logical extent",
        "536,576-byte combined page extent",
        "4,096-byte control page",
        "4,096-byte evidence page",
        "528,384-byte PlanV5 extent",
    ):
        if phrase not in implementation:
            raise ValidationFailure(f"V54 lifecycle contract lacks {phrase}")
    if (
        "old seven-argument domain move" in detail["forbidden"]
        or "old six-slot domain move" not in detail["forbidden"]
        or "24-byte move entry" not in detail["forbidden"]
    ):
        raise ValidationFailure("V54 domain-move stale-ABI negative drifted")

    task = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in task["paths"]}
    expected_paths = {
        VALIDATOR_OUTPUTS[0]: _existing_file_output(VALIDATOR_OUTPUTS[0]),
        VALIDATOR_OUTPUTS[1]: _new_file_output(VALIDATOR_OUTPUTS[1]),
    }
    edges = {
        row["locator"]: row for row in task["command_output_edges"]
    }
    catalog = {
        row["locator"]: row
        for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == TASK_ID
    }
    for locator in VALIDATOR_OUTPUTS:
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
            raise ValidationFailure(f"V54 contract-runner ownership drifted: {locator}")
    if task["declared_output_locators"] != sorted(
        task["declared_output_locators"], key=str.encode
    ):
        raise ValidationFailure("V54 V1-023A output locators are not sorted")
    if any(negative not in task["negative_tests"] for negative in NEGATIVE_ROWS):
        raise ValidationFailure("V54 contract-runner negative closure is incomplete")
    for authored in (
        "E:" + VALIDATOR_OUTPUTS[0],
        "N:" + VALIDATOR_OUTPUTS[1],
    ):
        if detail["files"].count(authored) != 1:
            raise ValidationFailure(f"V54 authored runner ownership drifted: {authored}")

    later = _io_task(generation["task_io"], "V1-025")
    later_path = next(
        row for row in later["paths"] if row["locator"] == VALIDATOR_DIR
    )
    if later_path["producer_closure"] != [
        "authority-baseline", TASK_ID, "V1-025"
    ]:
        raise ValidationFailure("V54 V1-025 validator producer closure is stale")

    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    output_claims = [
        row["output_locator_ids"][0]
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    ]
    if output_claims != task["declared_output_locators"]:
        raise ValidationFailure("V54 V1-023A output proof closure is stale")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    if family["selector_ids"] != task["declared_output_locators"]:
        raise ValidationFailure("V54 V1-023A output mutation closure is stale")
    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    artifact_locators = [
        row["locator"]
        for row in evidence["validator_dispatch"]["artifact_contracts"]
    ]
    if any(locator not in artifact_locators for locator in VALIDATOR_OUTPUTS):
        raise ValidationFailure("V54 V1-023A evidence artifact closure is stale")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V53_POINTER).read_bytes()).hexdigest() != V53_POINTER_SHA256:
        raise ValidationFailure("immutable Product V53 predecessor drift")
    if generation.get("generation") != "product-orchestration-v54":
        raise ValidationFailure("V54 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v54",
        "task_io": "tetra.v1.roadmap.task-io.v54",
        "capabilities": "tetra.v1.external-capabilities.v53",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v53",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v54",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v54",
        "coverage": "tetra.v1.roadmap.coverage.v54",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v53"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V54 {key} schema mismatch")

    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V54 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V54 proof-reference closure mismatch: "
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
                f"{evidence['task_id']} V54 evidence dispatch proof hash mismatch"
            )

    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in zip(_V53.OUTPUT_ORDER, OUTPUT_ORDER, strict=True)
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V53 authority locator remains: " + ", ".join(stale)
        )
    _validate_runner_ownership(generation)
    _V53._V52._V51._V50._V49._V48._validate_v1_041v_runtime_harness(
        root, generation
    )
    _V53._V52._validate_repair(generation)
    _V53._validate_focused_test_ownership(generation)
    v1_033 = _io_task(generation["task_io"], "V1-033")
    if (
        _V53._V52._V51._command(
            v1_033, _V53._V52._V51.INTEGRATION_COMMAND_ID
        ).get("argv")
        != _V53._V52._V51.NEW_INTEGRATION_ARGV
        or _V53._V52._V51.NEGATIVE_ROW not in v1_033["negative_tests"]
    ):
        raise ValidationFailure("V54 lost the V51 V1-033 integration repair")
    _validate_v1_023a_contract(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v56"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "V1_023A_CONTRACT_RUNNER_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_023A_CONTRACT_RUNNER_AND_LAYOUT_AUTHORITY_CONFLICT"
        or successor.get("observed_failure_code")
        != "V1_023A_CONTRACTS_ONLY_RUNNER_UNOWNED"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("mismatched_command_ids") != [INTEGRATION_COMMAND_ID]
        or successor.get("assigned_output_locators") != list(VALIDATOR_OUTPUTS)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V54 successor invalidation closure mismatch")
    for retained in (
        "V1-021#implementation", "V1-022#implementation",
        "V1-033#implementation", "V1-041#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V54 invalidated retained phase {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V53_POINTER).read_bytes()).hexdigest() != V53_POINTER_SHA256:
        raise ValidationFailure("immutable Product V53 predecessor drift")
    _V53.validate_generation(root, _V53.load_generation(root))


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            _V53._V52._V51._V50._V49._V48.CAPABILITY_ID,
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_023a_contract_runner_output_count": len(VALIDATOR_OUTPUTS),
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
        "# Tetra v1 Product Orchestration V54 V1-023A contract-runner repair\n\n"
        "V54 preserves immutable V53, bootstrap trust and every completed "
        "predecessor implementation. It replaces the stale monolithic "
        "lifecycle wording with the V37 split extents, identifies the old "
        "domain-move ABI as six slots with 24-byte entries, and assigns the "
        "exact existing validator entry point plus one new RED/negative test "
        "to V1-023A. The later V1-025 owner consumes that successor through an "
        "explicit producer closure. Every selector and dependent proof digest "
        "is refreshed, and exactly the descendants of "
        "`V1-023A#implementation` are invalidated. No compatibility fallback, "
        "stale restamp, simulated capability, runtime execution claim or "
        "evidence promotion is added.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v54",
        "generation": "product-orchestration-v54",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v53",
        "generation": "product-orchestration-v54",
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
        "schema": "tetra.v1.roadmap.generation-closure.v52",
        "generation": "product-orchestration-v54",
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
        b"tetra-product-orchestration-v54\0"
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
        "schema": "tetra.v1.authority-manifest.v54",
        "manifest_version": 54,
        "generation": "product-orchestration-v54",
        "active": True,
        "predecessor": {
            "path": V53_POINTER,
            "sha256": V53_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V54 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V54 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V54 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V54 active manifest is not canonical JSON")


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
                "authoritative V54 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V54 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v54-stage-", dir=root))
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
                "published V54 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V54 V1-023A contract-runner renderer"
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
        print(f"product-orchestration-v54: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
