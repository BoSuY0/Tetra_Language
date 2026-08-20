#!/usr/bin/env python3
"""Publish V66 with one atomic V1-042 runtime-trust transaction."""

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
    """The V66 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]

V65_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v65.py"

V65_POINTER = "docs/contracts/release/v1-authority-manifest.v65.json"

V65_POINTER_SHA256 = (
    "9305465ed7f83ad43771d9471233aa71a57839a7034d9bd9bc6689bc8d655005"
)

TASK_ID = "V1-042"

SOURCE_PHASE = "V1-042#implementation"

NEXT_READY_PHASE = SOURCE_PHASE

INVENTORY_PATH = "docs/contracts/runtime/runtime-object-trust-manifest.v1.json"

SUCCESSOR_PATH = (
    "docs/architecture/kernel_memrt_runtime_trust_transaction_successor_v1.md"
)

IMPLEMENTATION_PRODUCER_ID = "V1-042.implementation_producer.0"

IMPLEMENTATION_CLAUSE = (
    " Regenerate compiler/internal/runtimeobjecttrust/generated_linux_x64_v1.go "
    "and docs/contracts/runtime/runtime-object-trust-manifest.v1.json atomically "
    "with one official runtime-object-trust generator invocation after every "
    "trusted-unit source change, then replay the same invocation and require "
    "byte equality for both outputs."
)

NEGATIVE_CLAUSE = (
    "Do not generate only the embedded runtime-trust Go file or only its JSON "
    "inventory, copy stale inventory fields, edit either generated output by "
    "hand, commit an overlay result, or bind the inventory to an evidence "
    "producer."
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v66"

GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v66"

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v66.json",
    "docs/contracts/release/v1-roadmap-task-io.v66.json",
    "docs/contracts/release/v1-external-capabilities.v65.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v65.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v66.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v66.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v68.json",
    "docs/contracts/release/v1-roadmap-coverage.v66.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v65.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v66.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v65.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v64.json",
    (
        "docs/plans/2026-08-20-tetra-v1-product-orchestration-v66-"
        "v1-042-runtime-trust-transaction-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v66.json",
    "docs/contracts/release/v1-authority-manifest.v66.json",
)

ACTIVE_POINTER = OUTPUT_ORDER[-1]

GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]

SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]

SOURCE_PATHS = (
    V65_POINTER,
    "scripts/release/v1_0/product_orchestration_v65.py",
    "scripts/release/v1_0/validate-v1-roadmap-v65.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v65_v1_042_runtime_free_row_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v66.py",
    "scripts/release/v1_0/validate-v1-roadmap-v66.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v66_v1_042_runtime_trust_transaction_successor_test.py"
    ),
    SUCCESSOR_PATH,
)

JOURNAL = ".product-orchestration-v66-transaction.json"

def _load_v65_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v65_for_v66", V65_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V65 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module

_V65 = _load_v65_module()
_BASE = _V65._BASE
_PHASE_PROJECTION = _V65._PHASE_PROJECTION

_PATH_REPLACEMENTS = dict(zip(_V65.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V65._json_bytes(value, canonical=canonical)

def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V65._load(root, relative)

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
    for old, new in (
        ("product-orchestration-v65", "product-orchestration-v66"),
        ("tetra.v1.roadmap.task-graph.v65", "tetra.v1.roadmap.task-graph.v66"),
        ("tetra.v1.roadmap.task-io.v65", "tetra.v1.roadmap.task-io.v66"),
        ("tetra.v1.external-capabilities.v64", "tetra.v1.external-capabilities.v65"),
        (
            "tetra.v1.roadmap.evidence-contracts.v64",
            "tetra.v1.roadmap.evidence-contracts.v65",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v65",
            "tetra.v1.roadmap.proof-registry.v66",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v65",
            "tetra.v1.roadmap.proof-case-manifest.v66",
        ),
        ("tetra.v1.roadmap.proof-cases.v65", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v67", "tetra.v1.invalidation-graph.v68"),
        ("tetra.v1.roadmap.coverage.v65", "tetra.v1.roadmap.coverage.v66"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v64",
            "tetra.v1.roadmap.local-output-contract-catalog.v65",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v65",
            "tetra.v1.roadmap-authority-registry.v66",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v64",
            "tetra.v1.roadmap.output-content-registry.v65",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v63",
            "tetra.v1.roadmap.generation-closure.v64",
        ),
        ("tetra.v1.authority-manifest.v65", "tetra.v1.authority-manifest.v66"),
    ):
        value = value.replace(old, new)
    return value

def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)

def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)

def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )

def _evidence_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)

def _authority_read_path(locator: str) -> dict[str, Any]:
    return _V65._authority_read_path(locator)

def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V66 invalidation source is absent")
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

def _inventory_output_path() -> dict[str, Any]:
    return {
        "locator": INVENTORY_PATH,
        "kind": "file",
        "role": "generated",
        "scope": "exact",
        "access": "read_write",
        "producer": TASK_ID,
        "baseline_producer": "V1-032R",
        "output_owner": TASK_ID,
        "producer_closure": ["V1-032R", TASK_ID],
        "baseline_state": "producer_tree_closure",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }

def _inventory_output_edge() -> dict[str, Any]:
    return {
        "locator": INVENTORY_PATH,
        "producer_command_id": IMPLEMENTATION_PRODUCER_ID,
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }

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
        row
        for row in manifest["cases"]
        if row["source_id"] != family["family_id"]
    ]
    expanded: list[dict[str, Any]] = []
    index = 0
    for selector in selectors:
        selector_sha = hashlib.sha256(selector.encode("utf-8")).hexdigest()
        for binding in family["operator_bindings"]:
            index += 1
            row = copy.deepcopy(templates[binding["mutation_operator_id"]])
            row.update(
                {
                    "case_id": (
                        f"{task_id}.{family['family_id']}.{index:06d}."
                        f"{selector_sha}"
                    ),
                    "task_id": task_id,
                    "selector_id": selector,
                    "selector_sha256": selector_sha,
                    "mutation_operator_id": binding["mutation_operator_id"],
                    "mutation_parameters": copy.deepcopy(
                        binding["mutation_parameters"]
                    ),
                    "fault_point_id": binding["fault_point_id"],
                    "expected_exit_class": binding["expected_exit_class"],
                    "expected_exit_code": binding["expected_exit_code"],
                    "expected_diagnostic_code": binding[
                        "expected_diagnostic_code"
                    ],
                    "expected_verdict": binding["expected_verdict"],
                    "rollback_profile_id": binding["rollback_profile_id"],
                }
            )
            expanded.append(row)
    manifest["cases"] = sorted(
        [*retained, *expanded], key=lambda row: row["case_id"].encode()
    )

def _refresh_local_output_catalog(generation: dict[str, Any]) -> None:
    tasks = [
        *generation["task_io"]["bootstrap_tasks"],
        *generation["task_io"]["tasks"],
    ]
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
            rows.append(
                {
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
                }
            )
    rows.sort(
        key=lambda row: (
            task_order[row["task_id"]],
            row["locator"].encode("utf-8"),
        )
    )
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
    generation["local_output_catalog"].update(
        {
            "rows": rows,
            "local_output_count": len(rows),
            "contract_kind_counts": counts,
            "local_output_topology_sha256": hashlib.sha256(preimage).hexdigest(),
        }
    )

def _repair_output_proof_closure(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    outputs = task["declared_output_locators"]
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    existing_claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    if [
        locator for locator in outputs if locator not in existing_claims
    ] != [INVENTORY_PATH]:
        raise ValidationFailure("V65 V1-042 missing RTM output closure is not exact")
    template = next(
        row
        for row in existing_claims.values()
        if row["predicate_module_id"] == "DECLARED_BYTES_OUTPUT_V1"
    )
    summary = (
        f"Exact declared output {INVENTORY_PATH} is valid and producer-bound."
    )
    claim = copy.deepcopy(template)
    claim.update(
        {
            "claim_id": (
                f"TASK.{TASK_ID}.OUTPUT."
                + hashlib.sha256(INVENTORY_PATH.encode("utf-8")).hexdigest()
            ),
            "summary": summary,
            "provenance_text_sha256": hashlib.sha256(
                summary.encode("utf-8")
            ).hexdigest(),
            "producer_command_ids": [IMPLEMENTATION_PRODUCER_ID],
            "output_locator_ids": [INVENTORY_PATH],
            "predicate_module_id": "DECLARED_BYTES_OUTPUT_V1",
            "predicate_parameters": {
                "digest_rule": "sha256-exact-bytes",
                "locator": INVENTORY_PATH,
                "producer_command_id": IMPLEMENTATION_PRODUCER_ID,
            },
        }
    )
    existing_claims[INVENTORY_PATH] = claim
    claims = [existing_claims[locator] for locator in outputs]
    aggregate = copy.deepcopy(
        next(
            row
            for row in proof["done_claims"]
            if row["claim_kind"] == "TASK_AGGREGATE"
        )
    )
    aggregate["output_locator_ids"] = copy.deepcopy(outputs)
    aggregate["producer_command_ids"] = sorted(
        {
            command
            for row in claims
            for command in row["producer_command_ids"]
        },
        key=str.encode,
    )
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        (row["claim_id"] for row in claims), key=str.encode
    )
    proof["done_claims"] = [*claims, aggregate]

    manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    output_family = next(
        row
        for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _regenerate_family_cases(TASK_ID, output_family, manifest, outputs)
    for row in manifest["cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)
    for row in proof["domain_failure_cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)

    task["evidence_requirements"] = [
        *(row["summary"] for row in claims),
        aggregate["summary"],
    ]
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    old_requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    bytes_requirement = next(
        row
        for row in evidence["task_specific_requirements"]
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
        requirement.update(
            {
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
            }
        )
        requirements.append(requirement)
        artifacts.append(artifact)
    aggregate_requirement = copy.deepcopy(
        old_requirements[aggregate["claim_id"]]
    )
    aggregate_requirement.update(
        {
            "id": f"{TASK_ID}.claim-validator.{len(claims)}",
            "claim_id": aggregate["claim_id"],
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
        }
    )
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

def _repair_runtime_trust_transaction(generation: dict[str, Any]) -> None:
    graph = _graph_task(generation["task_graph"], TASK_ID)
    detail = graph["authored_task_detail"]
    files = detail["files"]
    if "G:" + INVENTORY_PATH in files or "E:" + SUCCESSOR_PATH in files:
        raise ValidationFailure("V65 already binds the V66 RTM transaction")
    architecture_indexes = [
        index
        for index, item in enumerate(files)
        if item.startswith("E:docs/architecture/")
    ]
    if not architecture_indexes:
        raise ValidationFailure("V1-042 has no architecture input boundary")
    files.insert(architecture_indexes[-1] + 1, "E:" + SUCCESSOR_PATH)
    compiler_index = next(
        index for index, item in enumerate(files) if item.startswith("E:compiler")
    )
    files.insert(compiler_index, "G:" + INVENTORY_PATH)
    if IMPLEMENTATION_CLAUSE in detail["implement"][2]:
        raise ValidationFailure("V65 already carries the V66 RTM implementation")
    old_forbidden = detail["forbidden"]
    detail["implement"][2] += IMPLEMENTATION_CLAUSE
    detail["forbidden"] = old_forbidden + " " + NEGATIVE_CLAUSE

    task = _io_task(generation["task_io"], TASK_ID)
    if any(
        row["locator"] in {INVENTORY_PATH, SUCCESSOR_PATH}
        for row in task["paths"]
    ):
        raise ValidationFailure("V65 V1-042 already owns a V66 RTM path")
    task["paths"].extend(
        [_inventory_output_path(), _authority_read_path(SUCCESSOR_PATH)]
    )
    task["paths"].sort(key=lambda row: row["locator"].encode())
    task["generated_outputs"] = sorted(
        [*task["generated_outputs"], INVENTORY_PATH], key=str.encode
    )
    task["declared_output_locators"] = sorted(
        [*task["declared_output_locators"], INVENTORY_PATH], key=str.encode
    )
    task["command_output_edges"].append(_inventory_output_edge())
    task["command_output_edges"].sort(
        key=lambda row: row["locator"].encode()
    )
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V65 V1-042 negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    first_rule = proof["forbidden_rules"][0]
    if first_rule["summary"] != old_forbidden:
        raise ValidationFailure("V65 V1-042 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if not evidence["negative_tests"] or evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V65 V1-042 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]

    _repair_output_proof_closure(generation)
    _V65._V64._V63._regenerate_input_family(generation, TASK_ID)
    _refresh_local_output_catalog(generation)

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
        "generation": "product-orchestration-v66",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }

def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V65.load_generation(root)
    _V65.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v66"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v66",
        "task_io": "tetra.v1.roadmap.task-io.v66",
        "capabilities": "tetra.v1.external-capabilities.v65",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v65",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v66",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v66",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v65"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v66"}
        )
    _repair_runtime_trust_transaction(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V66 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v68",
        "generation": "product-orchestration-v66",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "KERNEL_MEMRT_RUNTIME_TRUST_TRANSACTION_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042_RTM_ATOMIC_OUTPUT_AUTHORITY_CONTRADICTION",
            "observed_failure_codes": [
                "V1_042_RTM_INVENTORY_OUTPUT_UNOWNED",
                "RTM2003_INVENTORY_HEADER_OR_CARDINALITY_MISMATCH",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": [
                OUTPUT_ORDER[0],
                OUTPUT_ORDER[1],
                OUTPUT_ORDER[3],
                OUTPUT_ORDER[4],
                OUTPUT_ORDER[8],
                OUTPUT_ORDER[10],
            ],
            "repaired_contract_fields": [
                "runtime_trust_atomic_generated_output",
                "runtime_trust_inventory_task_path",
                "runtime_trust_inventory_producer_edge",
                "runtime_trust_inventory_proof_claim",
                "runtime_trust_inventory_evidence_contract",
                "runtime_trust_inventory_output_catalog",
                "runtime_trust_partial_generation_negative",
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
                f"{task['task_id']} V66 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V66 product runner owner path drifted"
            )

def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V66 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V66 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V66 {key} digest closure drifted")

    predecessor = _V65.load_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    current_manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    old_proof = _proof_contract(predecessor["proof_modules"], TASK_ID)
    current_proof = _proof_contract(generation["proof_modules"], TASK_ID)
    old_families = {
        row["family_id"]: row for row in old_proof["universal_case_families"]
    }
    current_families = {
        row["family_id"]: row
        for row in current_proof["universal_case_families"]
    }
    input_delta = (
        len(current_families["U02-INPUT"]["selector_ids"])
        - len(old_families["U02-INPUT"]["selector_ids"])
    )
    output_delta = (
        len(current_families["U04-OUTPUT"]["selector_ids"])
        - len(old_families["U04-OUTPUT"]["selector_ids"])
    )
    if input_delta != 2 or output_delta != 1:
        raise ValidationFailure("V66 V1-042 selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
        + output_delta
        * len(current_families["U04-OUTPUT"]["operator_bindings"])
    )
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(
                f"V66 {task_id} proof-case cardinality drifted"
            )
    expected_total = (
        predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    )
    if generation["proof_cases"]["expanded_case_count"] != expected_total:
        raise ValidationFailure("V66 global proof-case cardinality drifted")
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        expected = proofs[evidence["task_id"]]["proof_contract_sha256"]
        actual = evidence["validator_dispatch"]["pass_predicate"][
            "proof_contract_sha256"
        ]
        if actual != expected:
            raise ValidationFailure(
                f"{evidence['task_id']} V66 evidence proof hash mismatch"
            )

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
        or scoped.get("generation") != "product-orchestration-v66"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V66 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V66 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"] if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V66 V1-023I command lost scoped registry")

def _validate_successor_contract(generation: dict[str, Any]) -> None:
    graph_ids = {
        task["id"]
        for task in generation["task_graph"]["tasks"]
        if "E:" + SUCCESSOR_PATH in task["authored_task_detail"]["files"]
    }
    io_ids = {
        task["task_id"]
        for task in generation["task_io"]["tasks"]
        if any(row["locator"] == SUCCESSOR_PATH for row in task["paths"])
    }
    if graph_ids != {TASK_ID} or io_ids != {TASK_ID}:
        raise ValidationFailure("V66 successor input task set is not exact")
    detail = _graph_task(generation["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    if (
        "G:" + INVENTORY_PATH not in detail["files"]
        or IMPLEMENTATION_CLAUSE not in detail["implement"][2]
        or NEGATIVE_CLAUSE not in detail["forbidden"]
    ):
        raise ValidationFailure("V66 V1-042 RTM authored contract drifted")
    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    edges = {
        row["locator"]: row for row in task["command_output_edges"]
    }
    if (
        paths.get(INVENTORY_PATH) != _inventory_output_path()
        or paths.get(SUCCESSOR_PATH) != _authority_read_path(SUCCESSOR_PATH)
        or INVENTORY_PATH not in task["generated_outputs"]
        or INVENTORY_PATH not in task["declared_output_locators"]
        or edges.get(INVENTORY_PATH) != _inventory_output_edge()
        or task["negative_tests"][0] != detail["forbidden"]
    ):
        raise ValidationFailure("V66 V1-042 RTM task-I/O boundary drifted")
    inventory_owners = {
        row["task_id"]: path
        for row in generation["task_io"]["tasks"]
        for path in row["paths"]
        if path["locator"] == INVENTORY_PATH and path.get("output_owner")
    }
    if set(inventory_owners) != {"V1-032R", TASK_ID}:
        raise ValidationFailure("V66 RTM inventory producer lineage drifted")

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    claim = claims.get(INVENTORY_PATH)
    if (
        claim is None
        or claim["producer_command_ids"] != [IMPLEMENTATION_PRODUCER_ID]
        or claim["predicate_parameters"] != {
            "digest_rule": "sha256-exact-bytes",
            "locator": INVENTORY_PATH,
            "producer_command_id": IMPLEMENTATION_PRODUCER_ID,
        }
        or evidence["negative_tests"][0] != detail["forbidden"]
    ):
        raise ValidationFailure("V66 RTM inventory proof ownership drifted")
    requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["claim_id"] == claim["claim_id"]
    )
    if (
        requirement["ordered_command_ids"] != [IMPLEMENTATION_PRODUCER_ID]
        or requirement["artifact_validators"][0]["locator"] != INVENTORY_PATH
        or claim["claim_id"] not in evidence["claim_ids"]
    ):
        raise ValidationFailure("V66 RTM inventory evidence ownership drifted")
    catalog = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    if catalog.get((TASK_ID, INVENTORY_PATH), {}).get(
        "availability_phase"
    ) != "implementation":
        raise ValidationFailure("V66 RTM inventory catalog ownership drifted")

    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(
        row["input_locator_ids"] != read_inputs for row in proof["done_claims"]
    ):
        raise ValidationFailure("V66 V1-042 proof input closure drifted")
    families = {
        row["family_id"]: row for row in proof["universal_case_families"]
    }
    if (
        families["U02-INPUT"]["selector_ids"] != read_inputs
        or families["U04-OUTPUT"]["selector_ids"]
        != task["declared_output_locators"]
    ):
        raise ValidationFailure("V66 V1-042 mutation selector closure drifted")
    first_rule = proof["forbidden_rules"][0]
    if (
        first_rule["summary"] != detail["forbidden"]
        or first_rule["provenance_text_sha256"]
        != hashlib.sha256(detail["forbidden"].encode("utf-8")).hexdigest()
    ):
        raise ValidationFailure("V66 V1-042 negative proof closure drifted")
    _V65._validate_successor_contract(generation)

def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if (
        hashlib.sha256((root / V65_POINTER).read_bytes()).hexdigest()
        != V65_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V65 predecessor drift")
    if generation.get("generation") != "product-orchestration-v66":
        raise ValidationFailure("V66 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v66",
        "task_io": "tetra.v1.roadmap.task-io.v66",
        "capabilities": "tetra.v1.external-capabilities.v65",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v65",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v66",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v66",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v65"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V66 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v66":
            raise ValidationFailure(f"V66 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V65 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(generation)
    try:
        _V65._V64._validate_repair(generation)
        _V65._V64._V63._validate_affected_tasks(generation)
        _V65._V64._V63._V62._validate_v1_042_contract(generation)
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v68"
        or invalidation.get("generation") != "product-orchestration-v66"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "KERNEL_MEMRT_RUNTIME_TRUST_TRANSACTION_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042_RTM_ATOMIC_OUTPUT_AUTHORITY_CONTRADICTION"
        or successor.get("observed_failure_codes")
        != [
            "V1_042_RTM_INVENTORY_OUTPUT_UNOWNED",
            "RTM2003_INVENTORY_HEADER_OR_CARDINALITY_MISMATCH",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get(
            "prior_product_implementation_reusable_outside_invalidation"
        )
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V66 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V66 invalidated retained phase {retained}")

def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"][
        "authority_successor_invalidation"
    ]["invalidated_phase_ids"]
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(
            _BASE._proof_ref_mismatches(generation)
        ),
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
        "# Tetra v1 Product Orchestration V66 RTM transaction repair\n\n"
        "V66 preserves immutable V65 and completed work outside the V1-042 "
        "descendant closure. It makes V1-042 regenerate the embedded Linux "
        "runtime-trust Go declaration and its JSON inventory as one official "
        "implementation transaction. The inventory keeps V1-032R as its "
        "baseline producer and becomes one exact V1-042 implementation output "
        "with matching task-I/O, producer, catalog, proof, evidence, mutation "
        "and invalidation closure. Partial generation, stale copying, manual "
        "editing, overlays, evidence restamps and external publication remain "
        "forbidden.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v66",
        "generation": "product-orchestration-v66",
        "active_pointer": ACTIVE_POINTER,
        "entries": [
            {
                "path": path,
                "kind": "FILE",
                "authority_class": (
                    "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"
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
        "schema": "tetra.v1.roadmap.output-content-registry.v65",
        "generation": "product-orchestration-v66",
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
        "schema": "tetra.v1.roadmap.generation-closure.v64",
        "generation": "product-orchestration-v66",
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
        b"tetra-product-orchestration-v66\0"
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
        "schema": "tetra.v1.authority-manifest.v66",
        "manifest_version": 66,
        "generation": "product-orchestration-v66",
        "active": True,
        "predecessor": {
            "path": V65_POINTER,
            "sha256": V65_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V66 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V66 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V66 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V66 active manifest is not canonical JSON")

def _matches_output(path: Path, expected: bytes) -> bool:
    return _V65._matches_output(path, expected)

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
                "authoritative V66 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V66 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v66-stage-", dir=root))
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
                "published V66 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V66 Runtime owner successor renderer"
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
        print(f"product-orchestration-v66: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
