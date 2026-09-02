#!/usr/bin/env python3
"""Publish V90 with exact V1-042S seccomp-validator ownership."""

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
    """The V90 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V89_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v89.py"
V89_POINTER = "docs/contracts/release/v1-authority-manifest.v89.json"
V89_POINTER_SHA256 = (
    "3bcdc2eb3c28dba5e4bed9e213cde4587af177b6f510943bc38b67f2bd659b85"
)
TASK_ID = "V1-042S"
SOURCE_PHASE = "V1-042S#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
BASE_ARCHITECTURE_PATH = "docs/architecture/seccomp_policy_compiler_v2.md"
PRIOR_SUCCESSOR_PATH = (
    "docs/architecture/"
    "seccomp_policy_compiler_v2_c1_r2_cap_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_seccomp_validator_ownership_successor_v1.md"
)
ACTIVE_CHAIN = "C17->L14->S3->X3->Y2->V3"
BASELINE_TASK_ID = "V1-041P"
SCHEMA_PATH = "docs/contracts/release/seccomp-policy-template.v3.schema.json"
ORACLE_PATH = "scripts/release/v1_0/verify-seccomp-program-v2.py"
OWNED_PATHS = (SCHEMA_PATH, ORACLE_PATH)
IMPLEMENTATION_PRODUCER = f"{TASK_ID}.implementation_producer.0"
NORMATIVE_PROJECTION = """\
schema=tetra.security.control-seal-seccomp-validator-ownership-successor.v1
decision=ADR-CONTROL-SEAL-SECCOMP-VALIDATOR-OWNERSHIP-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
baseline_producer=V1-041P
active_output_owner=V1-042S
owned_exact=docs/contracts/release/seccomp-policy-template.v3.schema.json,scripts/release/v1_0/verify-seccomp-program-v2.py
path_role=existing_modify
path_access=read_write
producer_closure=V1-041P,V1-042S
producer_command=V1-042S.implementation_producer.0
availability_phase=implementation
instruction_caps=B0_3072,C1_3072,W2_2048,R2_3072,H0_H1_H2_H3_4096
callsite_cap=272
broad_path_transfer=FORBIDDEN
compatibility_fallback=FORBIDDEN
invalidation_source=V1-042S#implementation
"""

IMPLEMENTATION_CLAUSE = (
    " Apply ADR-CONTROL-SEAL-SECCOMP-VALIDATOR-OWNERSHIP-SUCCESSOR-V1 "
    "exactly. Keep V1-041P as the immutable baseline producer and give "
    "V1-042S exact implementation-phase read/write ownership of only "
    "docs/contracts/release/seccomp-policy-template.v3.schema.json and "
    "scripts/release/v1_0/verify-seccomp-program-v2.py. Bind both paths to "
    "V1-042S.implementation_producer.0 and project them through declared "
    "outputs, proof claims, evidence requirements, mutation cases and the "
    "local-output catalog. Make the schema and independent oracle enforce "
    "the active 272-callsite cap and B0=3072/C1=3072/W2=2048/R2=3072/"
    "Host=4096 instruction-cap vector."
)
NEGATIVE_CLAUSE = (
    " Reject absent, read-only, partial or broad ownership for the active "
    "seccomp schema and oracle; any change to the immutable V1-041P rows; an "
    "evidence-phase producer edge; an omitted declared output, proof, "
    "evidence, mutation or catalog projection; retention of the historical "
    "256-callsite or C1/R2 2048-instruction bounds; restamping, cap "
    "negotiation, compatibility fallback or promotion."
)
DONE_SUFFIX = (
    " The V1-042S implementation producer owns the two exact active seccomp "
    "validator paths over the immutable V1-041P baseline, and the schema, "
    "independent oracle, compiler, finalizer and validator enforce one exact "
    "272-callsite and 3072/3072/2048/3072/4096 cap lineage."
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v90"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v90"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v90.json",
    "docs/contracts/release/v1-roadmap-task-io.v90.json",
    "docs/contracts/release/v1-external-capabilities.v89.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v89.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v90.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v90.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v92.json",
    "docs/contracts/release/v1-roadmap-coverage.v90.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v89.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v90.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v89.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v88.json",
    (
        "docs/plans/2026-08-22-tetra-v1-product-orchestration-v90-"
        "v1-042s-seccomp-validator-ownership-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v90.json",
    "docs/contracts/release/v1-authority-manifest.v90.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V89_POINTER,
    "scripts/release/v1_0/product_orchestration_v89.py",
    "scripts/release/v1_0/validate-v1-roadmap-v89.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v89_v1_042s_seccomp_c1_r2_cap_"
        "successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v90.py",
    "scripts/release/v1_0/validate-v1-roadmap-v90.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v90_v1_042s_seccomp_validator_ownership_"
        "successor_test.py"
    ),
    BASE_ARCHITECTURE_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v90-transaction.json"


def _load_v89_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v89_for_v90", V89_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V89 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V89 = _load_v89_module()
_BASE = _V89._BASE
_PHASE_PROJECTION = _V89._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V89.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _lineage_module(module: Any, newest: int, target: int) -> Any:
    for version in range(newest, target - 1, -1):
        module = getattr(module, f"_V{version}")
    return module


_V67 = _lineage_module(_V89, 88, 67)
_V63 = _lineage_module(_V89, 88, 63)


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V89._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V89._load(root, relative)


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_validator_ownership_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def validate_validator_ownership_successor(
    root: Path, payload: str | None = None
) -> None:
    prior = (root / PRIOR_SUCCESSOR_PATH).read_text(encoding="utf-8")
    if (
        "callsite_cap=272" not in prior
        or (
            "instruction_caps="
            "B0_3072,C1_3072,W2_2048,R2_3072,H0_H1_H2_H3_4096"
        )
        not in prior
    ):
        raise ValidationFailure("V89 active seccomp-cap predecessor drifted")
    for locator in OWNED_PATHS:
        if not (root / locator).is_file():
            raise ValidationFailure(f"V90 owned validator path is absent: {locator}")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = (
        "<!-- BEGIN CONTROL_SEAL_SECCOMP_VALIDATOR_OWNERSHIP_"
        "SUCCESSOR_V1 -->\n```text\n"
    )
    end = (
        "```\n<!-- END CONTROL_SEAL_SECCOMP_VALIDATOR_OWNERSHIP_"
        "SUCCESSOR_V1 -->"
    )
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure("V90 ownership normative projection is absent")
    projection = text.split(begin, 1)[1].split(end, 1)[0]
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V90 ownership normative projection drifted")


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
        ("product-orchestration-v89", "product-orchestration-v90"),
        ("tetra.v1.roadmap.task-graph.v89", "tetra.v1.roadmap.task-graph.v90"),
        ("tetra.v1.roadmap.task-io.v89", "tetra.v1.roadmap.task-io.v90"),
        ("tetra.v1.external-capabilities.v88", "tetra.v1.external-capabilities.v89"),
        (
            "tetra.v1.roadmap.evidence-contracts.v88",
            "tetra.v1.roadmap.evidence-contracts.v89",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v89",
            "tetra.v1.roadmap.proof-registry.v90",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v89",
            "tetra.v1.roadmap.proof-case-manifest.v90",
        ),
        ("tetra.v1.roadmap.proof-cases.v89", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v91", "tetra.v1.invalidation-graph.v92"),
        ("tetra.v1.roadmap.coverage.v89", "tetra.v1.roadmap.coverage.v90"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v88",
            "tetra.v1.roadmap.local-output-contract-catalog.v89",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v89",
            "tetra.v1.roadmap-authority-registry.v90",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v88",
            "tetra.v1.roadmap.output-content-registry.v89",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v87",
            "tetra.v1.roadmap.generation-closure.v88",
        ),
        ("tetra.v1.authority-manifest.v89", "tetra.v1.authority-manifest.v90"),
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
    return _V89._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V89._descendants(nodes, edges, order, source)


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


def _owned_path(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "kind": "file",
        "role": "existing_modify",
        "scope": "exact",
        "access": "read_write",
        "producer": BASELINE_TASK_ID,
        "baseline_producer": BASELINE_TASK_ID,
        "output_owner": TASK_ID,
        "producer_closure": [BASELINE_TASK_ID, TASK_ID],
        "baseline_state": "must_exist_from_predecessor",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }


def _output_edge(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "producer_command_id": IMPLEMENTATION_PRODUCER,
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }


def _bytes_output_claim(
    template: dict[str, Any],
    locator: str,
    read_inputs: list[str],
) -> dict[str, Any]:
    summary = f"Exact declared output {locator} is valid and producer-bound."
    claim = copy.deepcopy(template)
    claim.update(
        {
            "claim_id": (
                f"TASK.{TASK_ID}.OUTPUT."
                + hashlib.sha256(locator.encode("utf-8")).hexdigest()
            ),
            "summary": summary,
            "provenance_text_sha256": hashlib.sha256(
                summary.encode("utf-8")
            ).hexdigest(),
            "producer_command_ids": [IMPLEMENTATION_PRODUCER],
            "input_locator_ids": copy.deepcopy(read_inputs),
            "output_locator_ids": [locator],
            "predicate_module_id": "DECLARED_BYTES_OUTPUT_V1",
            "predicate_parameters": {
                "digest_rule": "sha256-exact-bytes",
                "locator": locator,
                "producer_command_id": IMPLEMENTATION_PRODUCER,
            },
        }
    )
    return claim


def _repair_output_proof_and_evidence(
    generation: dict[str, Any],
    old_forbidden: str,
    old_done: str,
) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    outputs = task["declared_output_locators"]
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    _V63._regenerate_input_family(generation, TASK_ID)

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    claims_by_locator = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    missing = [locator for locator in outputs if locator not in claims_by_locator]
    if missing != list(OWNED_PATHS):
        raise ValidationFailure("V89 validator output-proof gap is not exact")
    json_template = next(
        row
        for row in claims_by_locator.values()
        if row["predicate_module_id"] == "DECLARED_JSON_OUTPUT_V1"
    )
    bytes_template = next(
        row
        for row in claims_by_locator.values()
        if row["predicate_module_id"] == "DECLARED_BYTES_OUTPUT_V1"
    )
    claims_by_locator[SCHEMA_PATH] = _V67._json_output_claim(
        json_template,
        SCHEMA_PATH,
        IMPLEMENTATION_PRODUCER,
        read_inputs,
    )
    claims_by_locator[ORACLE_PATH] = _bytes_output_claim(
        bytes_template,
        ORACLE_PATH,
        read_inputs,
    )
    for claim in claims_by_locator.values():
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)

    claims = [claims_by_locator[locator] for locator in outputs]
    detail = _graph_task(generation["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    aggregate = copy.deepcopy(
        next(
            row
            for row in proof["done_claims"]
            if row["claim_kind"] == "TASK_AGGREGATE"
        )
    )
    aggregate.update(
        {
            "summary": detail["done"],
            "provenance_text_sha256": hashlib.sha256(
                detail["done"].encode("utf-8")
            ).hexdigest(),
            "input_locator_ids": copy.deepcopy(read_inputs),
            "output_locator_ids": copy.deepcopy(outputs),
            "producer_command_ids": sorted(
                {
                    command_id
                    for claim in claims
                    for command_id in claim["producer_command_ids"]
                },
                key=str.encode,
            ),
        }
    )
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        (claim["claim_id"] for claim in claims), key=str.encode
    )
    proof["done_claims"] = [*claims, aggregate]

    output_family = next(
        row
        for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _V67._regenerate_family_cases(TASK_ID, output_family, manifest, outputs)
    for row in manifest["cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)
    for row in proof["domain_failure_cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)

    if proof["forbidden_rules"][0]["summary"] != old_forbidden:
        raise ValidationFailure("V89 proof negative contract drifted")
    proof["forbidden_rules"][0]["summary"] = detail["forbidden"]
    proof["forbidden_rules"][0]["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    task["evidence_requirements"] = [
        *(claim["summary"] for claim in claims),
        aggregate["summary"],
    ]
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != old_forbidden
        or evidence["evidence_requirements"][-1] != old_done
    ):
        raise ValidationFailure("V89 evidence text contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    old_requirements = {
        row["claim_id"]: row for row in evidence["task_specific_requirements"]
    }
    template_requirement = next(
        row
        for row in evidence["task_specific_requirements"]
        if row["artifact_validators"]
    )
    requirements: list[dict[str, Any]] = []
    artifacts: list[dict[str, Any]] = []
    for index, claim in enumerate(claims):
        requirement = copy.deepcopy(
            old_requirements.get(claim["claim_id"], template_requirement)
        )
        artifact = _V67._artifact_for_claim(claim)
        requirement.update(
            {
                "id": f"{TASK_ID}.claim-validator.{index}",
                "claim_id": claim["claim_id"],
                "ordered_command_ids": copy.deepcopy(
                    claim["producer_command_ids"]
                ),
                "artifact_validators": [copy.deepcopy(artifact)],
                "pass_predicate": {
                    "predicate_id": claim["predicate_module_id"],
                    "predicate_parameters": copy.deepcopy(
                        claim["predicate_parameters"]
                    ),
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
        *(claim["claim_id"] for claim in claims),
        aggregate["claim_id"],
    ]
    evidence["generated_outputs"] = copy.deepcopy(outputs)
    evidence["evidence_requirements"] = copy.deepcopy(
        task["evidence_requirements"]
    )
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = copy.deepcopy(
        evidence["claim_ids"]
    )
    _V67._refresh_local_output_catalog(generation)


def _repair_validator_ownership(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    base_marker = "E:" + BASE_ARCHITECTURE_PATH
    successor_marker = "E:" + SUCCESSOR_PATH
    prior_marker = "E:" + PRIOR_SUCCESSOR_PATH
    owned_markers = ["E:" + locator for locator in OWNED_PATHS]
    if (
        files.count(base_marker) != 1
        or files.count(prior_marker) != 1
        or successor_marker in files
        or any(marker in files for marker in owned_markers)
    ):
        raise ValidationFailure("V90 validator ownership source boundary drifted")
    insert_at = files.index(prior_marker) + 1
    files[insert_at:insert_at] = [successor_marker, *owned_markers]

    implementation = detail["implement"][2]
    old_forbidden = detail["forbidden"]
    old_done = detail["done"]
    if (
        IMPLEMENTATION_CLAUSE in implementation
        or NEGATIVE_CLAUSE in old_forbidden
        or DONE_SUFFIX in old_done
        or ACTIVE_CHAIN not in implementation
    ):
        raise ValidationFailure("V90 validator ownership task text drifted")
    detail["implement"][2] = implementation + IMPLEMENTATION_CLAUSE
    detail["forbidden"] = old_forbidden + NEGATIVE_CLAUSE
    detail["done"] = old_done + DONE_SUFFIX

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    if SCHEMA_PATH in paths:
        raise ValidationFailure("V89 unexpectedly owns the active seccomp schema")
    oracle = paths.get(ORACLE_PATH)
    if (
        oracle is None
        or oracle["access"] != "read"
        or oracle["producer"] != BASELINE_TASK_ID
        or oracle.get("output_owner") is not None
    ):
        raise ValidationFailure("V89 seccomp oracle baseline binding drifted")
    task["paths"] = [
        row for row in task["paths"] if row["locator"] != ORACLE_PATH
    ]
    task["paths"].append(_authority_read_path(SUCCESSOR_PATH))
    task["paths"].extend(_owned_path(locator) for locator in OWNED_PATHS)
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    edge_locators = {row["locator"] for row in task["command_output_edges"]}
    if edge_locators.intersection(OWNED_PATHS):
        raise ValidationFailure("V89 contains a partial validator output edge")
    task["command_output_edges"].extend(
        _output_edge(locator) for locator in OWNED_PATHS
    )
    task["command_output_edges"].sort(
        key=lambda row: row["locator"].encode("utf-8")
    )
    if set(task["declared_output_locators"]).intersection(OWNED_PATHS):
        raise ValidationFailure("V89 contains a partial validator output")
    task["declared_output_locators"].extend(OWNED_PATHS)
    task["declared_output_locators"].sort(key=str.encode)
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V89 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    _repair_output_proof_and_evidence(generation, old_forbidden, old_done)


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
        "generation": "product-orchestration-v90",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V89.load_generation(root)
    _V89.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v90"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v90",
        "task_io": "tetra.v1.roadmap.task-io.v90",
        "capabilities": "tetra.v1.external-capabilities.v89",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v89",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v90",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v90",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v89"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v90"}
        )
    _repair_validator_ownership(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V90 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v92",
        "generation": "product-orchestration-v90",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": (
                "CONTROL_SEAL_SECCOMP_VALIDATOR_OWNERSHIP_SUCCESSOR_V1"
            ),
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_ACTIVE_SECCOMP_VALIDATORS_ARE_NOT_WRITABLE",
            "observed_failure_codes": [
                "V1_042S_SECCOMP_SCHEMA_PATH_ABSENT",
                "V1_042S_SECCOMP_ORACLE_PATH_READ_ONLY",
                "V1_042S_SECCOMP_SCHEMA_CALLSITE_CAP_256",
                "V1_042S_SECCOMP_ORACLE_CALLSITE_CAP_256",
                "V1_042S_SECCOMP_ORACLE_C1_R2_CAP_2048",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "v1_042s_seccomp_schema_exact_read_write_owner",
                "v1_042s_seccomp_oracle_exact_read_write_owner",
                "v1_041p_immutable_baseline_producer",
                "v1_042s_implementation_producer_edges",
                "v1_042s_declared_output_proof_evidence_closure",
                "v1_042s_input_and_output_mutation_closure",
                "v1_042s_local_output_catalog_closure",
            ],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
            "invalidated_phase_ids": invalidated,
            "invalidated_phase_count": len(invalidated),
        },
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update(
        {
            "authority_repair_owner_task_id": "V1-100",
            "authority_repair_ready_phase_id": NEXT_READY_PHASE,
            "authority_repair_root_phase_ids": [SOURCE_PHASE],
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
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
        raise ValidationFailure("WK-EXE-02 V90 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V90 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V90 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V90 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V90 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V90 {key} digest closure drifted")

    predecessor = _V89.load_generation(root)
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
    if input_delta != 2 or output_delta != len(OWNED_PATHS):
        raise ValidationFailure("V90 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
        + output_delta
        * len(current_families["U04-OUTPUT"]["operator_bindings"])
    )
    if expected_delta != 12:
        raise ValidationFailure("V90 V1-042S proof-case delta is not twelve")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V90 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V90 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v90"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V90 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V90 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V90 V1-023I command lost scoped registry")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_validator_ownership_successor(root)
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
        raise ValidationFailure("V90 successor input task set is not exact")

    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    if (
        "E:" + BASE_ARCHITECTURE_PATH not in detail["files"]
        or "E:" + PRIOR_SUCCESSOR_PATH not in detail["files"]
        or "E:" + SUCCESSOR_PATH not in detail["files"]
        or IMPLEMENTATION_CLAUSE not in detail["implement"][2]
        or NEGATIVE_CLAUSE not in detail["forbidden"]
        or DONE_SUFFIX not in detail["done"]
        or ACTIVE_CHAIN not in detail["implement"][2]
    ):
        raise ValidationFailure("V90 V1-042S validator ownership drifted")
    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    if paths.get(SUCCESSOR_PATH) != _authority_read_path(SUCCESSOR_PATH):
        raise ValidationFailure("V90 task successor input drifted")
    edges = {
        row["locator"]: row for row in task["command_output_edges"]
    }
    for locator in OWNED_PATHS:
        if (
            paths.get(locator) != _owned_path(locator)
            or edges.get(locator) != _output_edge(locator)
            or locator not in task["declared_output_locators"]
            or "E:" + locator not in detail["files"]
        ):
            raise ValidationFailure(
                f"V90 exact validator ownership drifted: {locator}"
            )
    broad = {
        "docs/contracts/release",
        "scripts/release/v1_0",
    }
    if any(
        row["locator"] in broad and row.get("output_owner") == TASK_ID
        for row in task["paths"]
    ):
        raise ValidationFailure("V90 broad validator ownership is forbidden")
    if task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V90 task negative contract drifted")
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V90 proof input closure drifted")
    claims = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    if (
        claims.get(SCHEMA_PATH, {}).get("predicate_module_id")
        != "DECLARED_JSON_OUTPUT_V1"
        or claims.get(ORACLE_PATH, {}).get("predicate_module_id")
        != "DECLARED_BYTES_OUTPUT_V1"
        or any(
            claims.get(locator, {}).get("producer_command_ids")
            != [IMPLEMENTATION_PRODUCER]
            for locator in OWNED_PATHS
        )
    ):
        raise ValidationFailure("V90 validator output proof drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V90 proof/evidence text projection drifted")
    catalog = {
        (row["task_id"], row["locator"])
        for row in generation["local_output_catalog"]["rows"]
    }
    if any((TASK_ID, locator) not in catalog for locator in OWNED_PATHS):
        raise ValidationFailure("V90 validator output catalog drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v92"
        or invalidation.get("generation") != "product-orchestration-v90"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_SECCOMP_VALIDATOR_OWNERSHIP_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_ACTIVE_SECCOMP_VALIDATORS_ARE_NOT_WRITABLE"
        or successor.get("observed_failure_codes")
        != [
            "V1_042S_SECCOMP_SCHEMA_PATH_ABSENT",
            "V1_042S_SECCOMP_ORACLE_PATH_READ_ONLY",
            "V1_042S_SECCOMP_SCHEMA_CALLSITE_CAP_256",
            "V1_042S_SECCOMP_ORACLE_CALLSITE_CAP_256",
            "V1_042S_SECCOMP_ORACLE_C1_R2_CAP_2048",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("repaired_authority_locators") != list(OUTPUT_ORDER)
        or successor.get("repaired_contract_fields")
        != [
            "v1_042s_seccomp_schema_exact_read_write_owner",
            "v1_042s_seccomp_oracle_exact_read_write_owner",
            "v1_041p_immutable_baseline_producer",
            "v1_042s_implementation_producer_edges",
            "v1_042s_declared_output_proof_evidence_closure",
            "v1_042s_input_and_output_mutation_closure",
            "v1_042s_local_output_catalog_closure",
        ]
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V90 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041P#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V90 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if (
        hashlib.sha256((root / V89_POINTER).read_bytes()).hexdigest()
        != V89_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V89 predecessor drift")
    if generation.get("generation") != "product-orchestration-v90":
        raise ValidationFailure("V90 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v90",
        "task_io": "tetra.v1.roadmap.task-io.v90",
        "capabilities": "tetra.v1.external-capabilities.v89",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v89",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v90",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v90",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v89"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V90 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v90":
            raise ValidationFailure(f"V90 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V89 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    _validate_invalidation(generation)
    expected = _build_generation(root)
    if generation != expected:
        raise ValidationFailure("V90 generation differs from the exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_042s_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V90 seccomp validator ownership\n\n"
        "V90 preserves immutable V89 and completed work outside the V1-042S "
        "descendant closure. It assigns only the active seccomp template "
        "schema and independent oracle to the V1-042S implementation "
        "producer over the immutable V1-041P baseline. It preserves every "
        "other task owner and active seccomp bound.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate(
        (
            "task_graph", "task_io", "capabilities", "evidence",
            "proof_modules", "proof_cases", "invalidation", "coverage",
            "local_output_catalog",
        )
    ):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v90",
            "generation": "product-orchestration-v90",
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
        }
    )
    output_rows = [
        {
            "task_id": row["task_id"],
            "locator": row["locator"],
            "availability_phase": row["availability_phase"],
            "owner": row["task_id"],
        }
        for row in generation["local_output_catalog"]["rows"]
    ]
    values[OUTPUT_ORDER[10]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.output-content-registry.v89",
            "generation": "product-orchestration-v90",
            "rows": output_rows,
            "row_count": len(output_rows),
        }
    )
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
    values[OUTPUT_ORDER[11]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.generation-closure.v88",
            "generation": "product-orchestration-v90",
            "members": closure_members,
            "member_count": len(closure_members),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
        }
    )
    content_rows = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v90\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v90",
            "manifest_version": 90,
            "generation": "product-orchestration-v90",
            "active": True,
            "predecessor": {
                "path": V89_POINTER,
                "sha256": V89_POINTER_SHA256,
                "state": "IMMUTABLE_REPLAY_INPUT",
            },
            "native_authority": generation["native_authority"],
            "content_rows": content_rows,
            "content_row_count": len(content_rows),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
            "generation_sha256": generation_digest,
            "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST",
            "transition_policy": generation["transition_policy"],
            "promotion_policy": generation["promotion_policy"],
        },
        canonical=True,
    )
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V90 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V90 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V90 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V90 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V89._matches_output(path, expected)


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
                "authoritative V90 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V90 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v90-stage-", dir=root)
    )
    backups = stage / "backups"
    backups.mkdir()
    published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path
            target.parent.mkdir(parents=True, exist_ok=True)
            target.write_bytes(data)
        journal.write_bytes(
            _json_bytes(
                {
                    "schema": "tetra.v1.product-orchestration-transaction.v1",
                    "state": "PREPARED",
                    "output_order": list(OUTPUT_ORDER),
                    "active_pointer": ACTIVE_POINTER,
                },
                canonical=True,
            )
        )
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
                "published V90 member differs: " + ", ".join(stale)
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
        description=(
            "Product Orchestration V90 seccomp-validator ownership successor "
            "renderer"
        )
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try:
        if options.write_contracts:
            result = write_contract_sources(ROOT)
        else:
            result = run(ROOT, write=options.write)
    except (
        ValidationFailure,
        OSError,
        KeyError,
        StopIteration,
        TypeError,
        ValueError,
    ) as error:
        print(f"product-orchestration-v90: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
