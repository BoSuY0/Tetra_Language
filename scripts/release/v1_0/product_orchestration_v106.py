#!/usr/bin/env python3
"""Publish the V106 validation-only evidence receipt authority successor."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import struct
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V106 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V105_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v105.py"
V106_SOURCES_MODULE_PATH = (
    ROOT / "scripts/release/v1_0/product_orchestration_v106_sources.py"
)
V105_POINTER = "docs/contracts/release/v1-authority-manifest.v105.json"
V105_POINTER_SHA256 = (
    "2bdd428e77e06a4d46beadca4a0d4243a11b391d16c10e85f3e56d163c0b8e3b"
)
SOURCE_PHASE = "V1-012#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
TASK_ID = "V1-012"
REPAIRED_TASK_IDS = (
    "V1-012",
    "V1-013",
    "V1-082",
    "V1-088",
    "V1-111E",
    "V1-114E",
)
VALIDATION_RECEIPT_LOCATORS = {
    "V1-012": "reports/v1_0/integration/v1-012-validation-receipt.json",
    "V1-013": (
        "reports/v1_0/integration/baseline/v1-013-validation-receipt.json"
    ),
    "V1-082": "reports/v1_0/actors/v1-082-validation-receipt.json",
    "V1-088": "reports/v1_0/kernel/v1-088-validation-receipt.json",
    "V1-111E": "reports/v1_0/evidence/v1-111e-validation-receipt.json",
    "V1-114E": "reports/v1_0/evidence/v1-114e-validation-receipt.json",
}
SUCCESSOR_PATH = (
    "docs/architecture/validation_only_evidence_receipt_successor_v1.md"
)
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v106"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v106"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v106.json",
    "docs/contracts/release/v1-roadmap-task-io.v106.json",
    "docs/contracts/release/v1-external-capabilities.v105.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v105.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v106.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v106.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v108.json",
    "docs/contracts/release/v1-roadmap-coverage.v106.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v105.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v106.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v105.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v104.json",
    (
        "docs/plans/2026-08-24-tetra-v1-product-orchestration-v106-"
        "validation-only-evidence-receipt-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v106.json",
    "docs/contracts/release/v1-authority-manifest.v106.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
JOURNAL = ".product-orchestration-v106-transaction.json"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"required V106 module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V105 = _load_module(
    V105_MODULE_PATH,
    "tetra_product_orchestration_v105_for_v106",
)
_SOURCES = _load_module(
    V106_SOURCES_MODULE_PATH,
    "tetra_product_orchestration_v106_sources",
)
_BASE = _V105._BASE
_PHASE_PROJECTION = _V105._PHASE_PROJECTION
SOURCE_PATHS = tuple(_SOURCES.SOURCE_PATHS)
PREDECESSOR_SOURCE_COMMIT = _SOURCES.PREDECESSOR_SOURCE_COMMIT
_PATH_REPLACEMENTS = dict(zip(_V105.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V105_GENERATION_CACHE: dict[str, Any] | None = None
_V105_GENERATION_ROOT: Path | None = None
_V106_GENERATION_CACHE: dict[str, Any] | None = None
_V106_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V105._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V105._load(root, relative)


def _bytes_row(path: str, payload: bytes) -> dict[str, str]:
    return {
        "path": path,
        "bytes_u64": str(len(payload)),
        "sha256": hashlib.sha256(payload).hexdigest(),
    }


def _safe_source_path(path: str) -> bool:
    pure = PurePosixPath(path)
    return (
        bool(path)
        and "\\" not in path
        and not pure.is_absolute()
        and ".." not in pure.parts
        and str(pure) == path
    )


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V106 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V106 source inventory has duplicate paths")
    required = {
        V105_POINTER,
        SUCCESSOR_PATH,
        "scripts/release/v1_0/product_orchestration_v106.py",
        "scripts/release/v1_0/product_orchestration_v106_sources.py",
        "scripts/release/v1_0/validate-v1-roadmap-v106.py",
        (
            "tools/scriptstest/release_v10/"
            "product_orchestration_v106_validation_only_evidence_"
            "receipt_successor_test.py"
        ),
    }
    missing = sorted(required.difference(SOURCE_PATHS))
    if missing:
        raise ValidationFailure(
            "V106 required source bindings are absent: " + ", ".join(missing)
        )
    for path in SOURCE_PATHS:
        if not _safe_source_path(path) or not (root / path).is_file():
            raise ValidationFailure(f"V106 source path is invalid: {path}")


def _path_set_digest(paths: tuple[str, ...]) -> str:
    payload = "".join(path + "\n" for path in paths).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v106-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode("utf-8"))
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def validate_v105_snapshot(root: Path) -> None:
    global _V105_GENERATION_CACHE, _V105_GENERATION_ROOT
    root = root.resolve(strict=True)
    raw = (root / V105_POINTER).read_bytes()
    if hashlib.sha256(raw).hexdigest() != V105_POINTER_SHA256:
        raise ValidationFailure("immutable Product V105 predecessor drift")
    manifest = json.loads(raw)
    if raw != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("immutable Product V105 predecessor is not canonical")
    content_rows = manifest.get("content_rows", [])
    source_rows = manifest.get("source_rows", [])
    if (
        manifest.get("schema") != "tetra.v1.authority-manifest.v105"
        or manifest.get("manifest_version") != 105
        or manifest.get("generation") != "product-orchestration-v105"
        or not manifest.get("active")
        or manifest.get("content_row_count") != len(_V105.OUTPUT_ORDER) - 1
        or len(content_rows) != len(_V105.OUTPUT_ORDER) - 1
        or manifest.get("source_row_count") != len(source_rows)
        or not source_rows
    ):
        raise ValidationFailure("immutable Product V105 identity drift")
    for path, row in zip(_V105.OUTPUT_ORDER[:-1], content_rows, strict=True):
        payload = (root / path).read_bytes()
        if row != _bytes_row(path, payload):
            raise ValidationFailure(f"immutable Product V105 content drift: {path}")
    source_paths = [row.get("path") for row in source_rows]
    if source_paths != sorted(source_paths) or len(source_paths) != len(
        set(source_paths)
    ):
        raise ValidationFailure("immutable Product V105 source rows drift")
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v105\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    if manifest.get("generation_sha256") != generation_digest:
        raise ValidationFailure("immutable Product V105 generation digest drift")
    if _V105_GENERATION_CACHE is not None and _V105_GENERATION_ROOT == root:
        return
    generation = _V105.load_generation(root)
    if (
        generation.get("generation") != "product-orchestration-v105"
        or generation["task_graph"].get("schema")
        != "tetra.v1.roadmap.task-graph.v105"
        or generation["task_io"].get("schema")
        != "tetra.v1.roadmap.task-io.v105"
        or generation["proof_modules"].get("schema")
        != "tetra.v1.roadmap.proof-registry.v105"
        or generation["proof_cases"].get("schema")
        != "tetra.v1.roadmap.proof-case-manifest.v105"
    ):
        raise ValidationFailure("immutable Product V105 generation identity drift")
    _V105_GENERATION_CACHE = generation
    _V105_GENERATION_ROOT = root


def load_v105_generation(root: Path) -> dict[str, Any]:
    validate_v105_snapshot(root)
    if _V105_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V105 predecessor is absent")
    return copy.deepcopy(_V105_GENERATION_CACHE)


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
        ("product-orchestration-v105", "product-orchestration-v106"),
        ("tetra.v1.roadmap.task-graph.v105", "tetra.v1.roadmap.task-graph.v106"),
        ("tetra.v1.roadmap.task-io.v105", "tetra.v1.roadmap.task-io.v106"),
        ("tetra.v1.external-capabilities.v104", "tetra.v1.external-capabilities.v105"),
        (
            "tetra.v1.roadmap.evidence-contracts.v104",
            "tetra.v1.roadmap.evidence-contracts.v105",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v105",
            "tetra.v1.roadmap.proof-registry.v106",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v105",
            "tetra.v1.roadmap.proof-case-manifest.v106",
        ),
        ("tetra.v1.roadmap.proof-cases.v105", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v107", "tetra.v1.invalidation-graph.v108"),
        ("tetra.v1.roadmap.coverage.v105", "tetra.v1.roadmap.coverage.v106"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v104",
            "tetra.v1.roadmap.local-output-contract-catalog.v105",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v105",
            "tetra.v1.roadmap-authority-registry.v106",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v104",
            "tetra.v1.roadmap.output-content-registry.v105",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v103",
            "tetra.v1.roadmap.generation-closure.v104",
        ),
        ("tetra.v1.authority-manifest.v105", "tetra.v1.authority-manifest.v106"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _evidence_contract(
    container: dict[str, Any], task_id: str
) -> dict[str, Any]:
    return next(row for row in container["contracts"] if row["task_id"] == task_id)


def _task_domain_json_schema_id(task_id: str, locator: str) -> str:
    identity = hashlib.sha256(
        task_id.encode("utf-8") + b"\0" + locator.encode("utf-8")
    ).hexdigest()
    return f"urn:tetra:task-domain-json:v1:{task_id}:{identity}"


def _validation_receipt_path(task_id: str) -> dict[str, Any]:
    return {
        "locator": VALIDATION_RECEIPT_LOCATORS[task_id],
        "kind": "file",
        "role": "generated",
        "scope": "exact",
        "access": "write",
        "producer": task_id,
        "baseline_producer": task_id,
        "output_owner": task_id,
        "producer_closure": [task_id],
        "baseline_state": "producer_owned",
        "digest_rule": "sha256-exact-bytes",
        "availability_phase": "evidence",
        "consumption_phase": "evidence",
    }


def _output_edge(task_id: str) -> dict[str, Any]:
    return {
        "locator": VALIDATION_RECEIPT_LOCATORS[task_id],
        "producer_command_id": f"{task_id}.producer.0",
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    }


def _json_output_claim(
    template: dict[str, Any],
    task_id: str,
    locator: str,
    read_inputs: list[str],
) -> dict[str, Any]:
    producer = f"{task_id}.producer.0"
    summary = (
        f"Canonical validation-only receipt {locator} is source-, raw-evidence-, "
        "contract-, and producer-bound."
    )
    schema_id = _task_domain_json_schema_id(task_id, locator)
    claim = copy.deepcopy(template)
    claim.update(
        {
            "claim_id": (
                f"TASK.{task_id}.OUTPUT."
                + hashlib.sha256(locator.encode("utf-8")).hexdigest()
            ),
            "summary": summary,
            "provenance_text_sha256": hashlib.sha256(
                summary.encode("utf-8")
            ).hexdigest(),
            "producer_command_ids": [producer],
            "input_locator_ids": copy.deepcopy(read_inputs),
            "output_locator_ids": [locator],
            "predicate_module_id": "DECLARED_JSON_OUTPUT_V1",
            "predicate_parameters": {
                "canonicalization_policy": "RFC8785",
                "digest_rule": "sha256-exact-bytes",
                "duplicate_key_policy": "REJECT_DUPLICATE_KEYS",
                "locator": locator,
                "producer_command_id": producer,
                "schema_document_locator": "NONE",
                "schema_fragment": "NONE",
                "schema_id": schema_id,
                "schema_resolution_class": "PRODUCT_TASK_DOMAIN_VALIDATOR",
                "schema_resolution_id": schema_id,
                "schema_resolution_sha256": (
                    "BOUND_BY_OUTPUT_CONTENT_REGISTRY_V1"
                ),
                "validator_command_ids": [f"{task_id}.domain_validator.0"],
                "validator_source_paths": ["tools/cmd/validate-task-domain"],
            },
        }
    )
    return claim


def _artifact_for_claim(
    task_id: str, claim: dict[str, Any]
) -> dict[str, Any]:
    module = claim["predicate_module_id"]
    if module == "DECLARED_EVIDENCE_ENVELOPE_V1":
        content_kind = "EVIDENCE_ENVELOPE"
        schema_id = "tetra.release.evidence-envelope.v1"
    elif module == "DECLARED_JSON_OUTPUT_V1":
        content_kind = "JSON"
        schema_id = claim["predicate_parameters"]["schema_id"]
    else:
        raise ValidationFailure(
            f"V106 {task_id} unsupported repaired output predicate: {module}"
        )
    parameters = claim["predicate_parameters"]
    return {
        "locator": claim["output_locator_ids"][0],
        "content_contract_kind": content_kind,
        "schema_id": schema_id,
        "predicate_module_id": module,
        "predicate_parameters_sha256": hashlib.sha256(
            _json_bytes(parameters, canonical=True)
        ).hexdigest(),
        "validator_command_id": f"{task_id}.domain_validator.0",
    }


def _regenerate_output_family_cases(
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
            f"V106 {task_id} output family templates are incomplete"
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


def _repair_validation_only_task(
    generation: dict[str, Any], task_id: str
) -> None:
    receipt = VALIDATION_RECEIPT_LOCATORS[task_id]
    graph = _graph_task(generation["task_graph"], task_id)
    detail = graph["authored_task_detail"]
    evidence = _evidence_contract(generation["evidence"], task_id)
    evidence_artifact = evidence["evidence_artifact"]
    if receipt in detail["files"] or "G:" + receipt in detail["files"]:
        raise ValidationFailure(f"V105 already binds {task_id} validation receipt")
    evidence_marker = "G:" + evidence_artifact
    marker_count = detail["files"].count(evidence_marker)
    if marker_count == 1:
        detail["files"].insert(
            detail["files"].index(evidence_marker) + 1, "G:" + receipt
        )
    elif marker_count == 0:
        detail["files"].append("G:" + receipt)
    else:
        raise ValidationFailure(f"{task_id} evidence marker is duplicated")
    detail["done"] += (
        " The canonical validation-only receipt binds the clean source, raw "
        "evidence, contract, and producer without claiming implementation output."
    )

    task = _io_task(generation["task_io"], task_id)
    if receipt in task["declared_output_locators"]:
        raise ValidationFailure(f"V105 already declares {task_id} validation receipt")
    task["paths"].append(_validation_receipt_path(task_id))
    task["paths"].sort(key=lambda row: row["locator"].encode())
    task["command_output_edges"].append(_output_edge(task_id))
    task["command_output_edges"].sort(key=lambda row: row["locator"].encode())
    task["declared_output_locators"].append(receipt)
    task["declared_output_locators"].sort(key=str.encode)
    task["generated_outputs"].append(receipt)
    task["generated_outputs"].sort(key=str.encode)

    outputs = task["declared_output_locators"]
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    proof = _proof_contract(generation["proof_modules"], task_id)
    manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == task_id
    )
    claims_by_locator = {
        row["output_locator_ids"][0]: row
        for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    }
    if set(claims_by_locator) != {evidence_artifact}:
        raise ValidationFailure(f"{task_id} predecessor output-proof shape drifted")
    template = claims_by_locator[evidence_artifact]
    claims_by_locator[receipt] = _json_output_claim(
        template, task_id, receipt, read_inputs
    )
    for claim in claims_by_locator.values():
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
    claims = [claims_by_locator[locator] for locator in outputs]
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
    _regenerate_output_family_cases(task_id, output_family, manifest, outputs)
    for row in manifest["cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)
    for row in proof["domain_failure_cases"]:
        row["evidence_output_locator_ids"] = copy.deepcopy(outputs)

    task["evidence_requirements"] = [
        *(claim["summary"] for claim in claims),
        aggregate["summary"],
    ]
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
        artifact = _artifact_for_claim(task_id, claim)
        requirement.update(
            {
                "id": f"{task_id}.claim-validator.{index}",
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
            "id": f"{task_id}.claim-validator.{len(claims)}",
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
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = copy.deepcopy(
        evidence["claim_ids"]
    )


def _refresh_local_output_catalog(generation: dict[str, Any]) -> None:
    prior = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    tasks = [
        *generation["task_io"]["bootstrap_tasks"],
        *generation["task_io"]["tasks"],
    ]
    task_order = {task["task_id"]: index for index, task in enumerate(tasks)}
    rows: list[dict[str, Any]] = []
    for task in tasks:
        task_id = task["task_id"]
        for path in task["paths"]:
            if path.get("output_owner") != task_id or path.get("kind") == "external":
                continue
            key = (task_id, path["locator"])
            if key in prior:
                row = copy.deepcopy(prior[key])
                row["availability_phase"] = path["availability_phase"]
            elif path["locator"] == VALIDATION_RECEIPT_LOCATORS.get(task_id):
                row = {
                    "task_id": task_id,
                    "locator": path["locator"],
                    "locator_kind": "LOCAL_FILE",
                    "content_contract_kind": "JSON",
                    "schema_id": _task_domain_json_schema_id(
                        task_id, path["locator"]
                    ),
                    "availability_phase": path["availability_phase"],
                }
            else:
                raise ValidationFailure(
                    f"V106 local output metadata is absent: {task_id} {path['locator']}"
                )
            rows.append(row)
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


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "$" "{TETRA_ROADMAP_EXEC}",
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
        GLOBAL_PROOF_CASES_PATH,
        "--task",
        task_id,
        "--case",
        "$" "{TETRA_FAILURE_CASE_ID}",
        "--private-stage",
        "$" "{TETRA_PRIVATE_STAGE}",
        "--capability-receipt-root",
        "$" "{TETRA_CAPABILITY_RECEIPT_ROOT}",
        "--raw-result",
        "$" "{TETRA_MUTATION_RESULT}",
    ]


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V105._descendants(nodes, edges, order, source)


def validate_validation_only_evidence_receipt_successor(root: Path) -> None:
    validate_v105_snapshot(root)
    _validate_source_inventory(root)
    text = (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
    tick = chr(96)
    required_rows = (
        (
            f"{tick}{V105_POINTER}{tick} with exact SHA-256\n"
            f"{tick}{V105_POINTER_SHA256}{tick}"
        ),
        "V106 invalidates the exact closure rooted at `V1-012#implementation`.",
        "V1-012, V1-013, V1-082, V1-088, V1-111E, and V1-114E.",
        "The evidence envelope schema remains `tetra.release.evidence-envelope.v1`.",
        "does not\nauthorize external publication.",
    )
    for row in required_rows:
        if row not in text:
            raise ValidationFailure(f"V106 successor decision row drifted: {row}")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_validation_only_evidence_receipt_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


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
        "generation": "product-orchestration-v106",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "VALIDATION_ONLY_EVIDENCE_RECEIPT_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE,
        "source_phase_ids": [SOURCE_PHASE],
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "ENVELOPE_ONLY_EVIDENCE_OUTPUT_CYCLE",
        "observed_failure_codes": [
            "NO_INDEPENDENTLY_CAPTURABLE_OUTPUT",
            "EVIDENCE_ENVELOPE_SELF_PROOF_FORBIDDEN",
        ],
        "mismatched_task_ids": list(REPAIRED_TASK_IDS),
        "mismatched_command_ids": [],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": PREDECESSOR_SOURCE_COMMIT,
        "predecessor_authority_sha256": V105_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(SOURCE_PATHS),
        "source_content_set_sha256": _source_content_set_digest(root),
        "validation_receipt_schema": "tetra.release.validation-only-receipt.v1",
        "evidence_envelope_schema": "tetra.release.evidence-envelope.v1",
        "locator_change": "VERSIONED_AUTHORITY_SUCCESSOR_ONLY",
        "access_change": "NONE",
        "producer_change": "NONE",
        "output_owner_change": "NONE",
        "availability_phase_change": "NONE",
        "consumption_phase_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": list(VALIDATION_RECEIPT_LOCATORS.values()),
        "added_environment_bindings": [],
        "focused_command_change": "VALIDATION_RECEIPT_CAPTURE_AND_INDEPENDENT_VALIDATION",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "validation_only_receipt_output_ownership",
            "validation_only_receipt_proof_claim",
            "validation_only_receipt_domain_validation",
            "complete_successor_source_binding",
        ],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_validation_only_evidence_receipt_successor(root)
    predecessor = load_v105_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v106"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v106",
        "task_io": "tetra.v1.roadmap.task-io.v106",
        "capabilities": "tetra.v1.external-capabilities.v105",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v105",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v106",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v106",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v105"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v106"}
        )
    for task_id in REPAIRED_TASK_IDS:
        _repair_validation_only_task(generation, task_id)
    _refresh_local_output_catalog(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V106 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    if len(invalidated) != 252 or invalidated[0] != NEXT_READY_PHASE:
        raise ValidationFailure("V106 validation receipt invalidation drifted")
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v108",
        "generation": "product-orchestration-v106",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(
            root,
            invalidated,
        ),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update(
        {
            "authority_repair_owner_task_id": "V1-100",
            "authority_repair_ready_phase_id": NEXT_READY_PHASE,
            "authority_repair_root_phase_ids": [SOURCE_PHASE],
            "predecessor_authority_sha256": V105_POINTER_SHA256,
            "validation_receipt_schema": (
                "tetra.release.validation-only-receipt.v1"
            ),
            "validation_receipt_task_ids": list(REPAIRED_TASK_IDS),
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V106_GENERATION_CACHE, _V106_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V106_GENERATION_CACHE is None or _V106_GENERATION_ROOT != root:
        _V106_GENERATION_CACHE = _build_generation_uncached(root)
        _V106_GENERATION_ROOT = root
    return copy.deepcopy(_V106_GENERATION_CACHE)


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


def _validate_contract_delta(root: Path, generation: dict[str, Any]) -> None:
    expected = _replace(copy.deepcopy(load_v105_generation(root)))
    for task_id in REPAIRED_TASK_IDS:
        _repair_validation_only_task(expected, task_id)
    _refresh_local_output_catalog(expected)
    _BASE._refresh_selector_identities(expected["proof_cases"])
    _BASE._recompute_proof_closure(expected)
    for key in (
        "task_graph",
        "task_io",
        "capabilities",
        "evidence",
        "proof_modules",
        "proof_cases",
        "coverage",
        "local_output_catalog",
        "native_authority",
        "promotion_policy",
    ):
        if generation[key] != expected[key]:
            raise ValidationFailure(f"V106 unexpected Product contract delta: {key}")


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V106 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V106 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V106 {key} digest closure drifted")
    predecessor = load_v105_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    added_case_count = 0
    for manifest in generation["proof_cases"]["task_case_manifests"]:
        task_id = manifest["task_id"]
        expected_count = len(old_manifests[task_id]["cases"])
        if task_id in REPAIRED_TASK_IDS:
            proof = _proof_contract(generation["proof_modules"], task_id)
            family = next(
                row
                for row in proof["universal_case_families"]
                if row["family_id"] == "U04-OUTPUT"
            )
            increment = len(family["operator_bindings"])
            expected_count += increment
            added_case_count += increment
        if len(manifest["cases"]) != expected_count:
            raise ValidationFailure(
                f"V106 {task_id} proof-case cardinality drifted"
            )
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + added_case_count
    ):
        raise ValidationFailure("V106 global proof-case cardinality drifted")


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
        raise ValidationFailure("WK-EXE-02 V106 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V106 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(
            paths
        ):
            raise ValidationFailure(
                f"{task['task_id']} V106 product runner owner path drifted"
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
        or scoped.get("generation") != "product-orchestration-v106"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V106 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V106 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_path = command["argv"][command["argv"].index("--proof-cases") + 1]
    if proof_path != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V106 V1-023I command lost scoped registry")


def _validate_invalidation(root: Path, generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v108"
        or invalidation.get("generation") != "product-orchestration-v106"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor != _successor_invalidation(root, invalidated)
        or len(invalidated) != 252
        or invalidated[0] != NEXT_READY_PHASE
    ):
        raise ValidationFailure("V106 successor invalidation closure mismatch")
    for retained in (
        "V1-001#implementation",
        "V1-002#implementation",
        "V1-003#implementation",
        "V1-011#implementation",
        "V1-100#implementation",
        "V1-101#implementation",
    ):
        if retained in invalidated:
            raise ValidationFailure(f"V106 invalidated retained phase {retained}")


def _validate_repaired_tasks(generation: dict[str, Any]) -> None:
    catalog = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    for task_id in REPAIRED_TASK_IDS:
        receipt = VALIDATION_RECEIPT_LOCATORS[task_id]
        schema_id = _task_domain_json_schema_id(task_id, receipt)
        graph = _graph_task(generation["task_graph"], task_id)
        task = _io_task(generation["task_io"], task_id)
        evidence = _evidence_contract(generation["evidence"], task_id)
        proof = _proof_contract(generation["proof_modules"], task_id)
        artifacts = {
            row["locator"]: row
            for row in evidence["validator_dispatch"]["artifact_contracts"]
        }
        claims = {
            row["output_locator_ids"][0]: row
            for row in proof["done_claims"]
            if row["claim_kind"] == "DECLARED_OUTPUT"
        }
        path = next(
            (row for row in task["paths"] if row["locator"] == receipt), None
        )
        row = artifacts.get(receipt)
        claim = claims.get(receipt)
        catalog_row = catalog.get((task_id, receipt))
        if (
            "G:" + receipt not in graph["authored_task_detail"]["files"]
            or receipt not in task["declared_output_locators"]
            or receipt not in task["generated_outputs"]
            or path is None
            or path.get("output_owner") != task_id
            or path.get("availability_phase") != "evidence"
            or row is None
            or row.get("content_contract_kind") != "JSON"
            or row.get("schema_id") != schema_id
            or row.get("predicate_module_id") != "DECLARED_JSON_OUTPUT_V1"
            or claim is None
            or claim.get("predicate_module_id") != "DECLARED_JSON_OUTPUT_V1"
            or catalog_row is None
            or catalog_row.get("content_contract_kind") != "JSON"
            or catalog_row.get("schema_id") != schema_id
        ):
            raise ValidationFailure(
                f"V106 {task_id} validation receipt contract is incomplete"
            )
        evidence_artifact = artifacts.get(evidence["evidence_artifact"])
        if (
            evidence.get("envelope_schema")
            != "tetra.release.evidence-envelope.v1"
            or evidence_artifact is None
            or evidence_artifact.get("content_contract_kind")
            != "EVIDENCE_ENVELOPE"
        ):
            raise ValidationFailure(
                f"V106 {task_id} evidence envelope contract was weakened"
            )


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_validation_only_evidence_receipt_successor(root)
    if generation.get("generation") != "product-orchestration-v106":
        raise ValidationFailure("V106 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v106",
        "task_io": "tetra.v1.roadmap.task-io.v106",
        "capabilities": "tetra.v1.external-capabilities.v105",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v105",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v106",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v106",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v105"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V106 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v106":
            raise ValidationFailure(f"V106 {key} generation mismatch")
    stale_probe = copy.deepcopy(generation)
    stale_probe["invalidation"]["authority_successor_invalidation"][
        "repaired_authority_locators"
    ] = []
    encoded = json.dumps(stale_probe, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V105 authority locator remains: " + ", ".join(stale)
        )
    _validate_contract_delta(root, generation)
    _validate_repaired_tasks(generation)
    _validate_invalidation(root, generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V106 generation differs from the exact successor")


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
        "v1_012_expanded_proof_case_count": proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V106 validation receipt successor\n\n"
        "V106 preserves immutable V105. It gives each validation-only task in\n"
        "the invalidated closure one canonical, task-owned receipt. Capture and\n"
        "independent validation bind the source, raw evidence, and contract.\n"
        f"V106 binds a complete source delta of {len(SOURCE_PATHS)} files. The\n"
        "V1-012 implementation closure\n"
        "contains 252 phases. V1-012 is the next repository-local phase.\n"
        "External publication is not authorized.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate(
        (
            "task_graph",
            "task_io",
            "capabilities",
            "evidence",
            "proof_modules",
            "proof_cases",
            "invalidation",
            "coverage",
            "local_output_catalog",
        )
    ):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key], canonical=True)
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v106",
            "generation": "product-orchestration-v106",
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
        },
        canonical=True,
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
            "schema": "tetra.v1.roadmap.output-content-registry.v105",
            "generation": "product-orchestration-v106",
            "rows": output_rows,
            "row_count": len(output_rows),
        },
        canonical=True,
    )
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"],
        canonical=True,
    )
    source_rows = [
        _bytes_row(path, (root / path).read_bytes()) for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [_bytes_row(path, values[path]) for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.generation-closure.v104",
            "generation": "product-orchestration-v106",
            "members": closure_members,
            "member_count": len(closure_members),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
        },
        canonical=True,
    )
    content_rows = [_bytes_row(path, values[path]) for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v106\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v106",
            "manifest_version": 106,
            "generation": "product-orchestration-v106",
            "active": True,
            "predecessor": {
                "path": V105_POINTER,
                "sha256": V105_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V106 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V106 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != _bytes_row(path, outputs[path]):
            raise ValidationFailure(f"mixed or stale V106 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        if row != _bytes_row(path, (root / path).read_bytes()):
            raise ValidationFailure(f"V106 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V106 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V105._matches_output(path, expected)


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [
            path
            for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V106 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V106 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v106-stage-", dir=root)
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
            path
            for path, data in outputs.items()
            if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "published V106 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V106 validation receipt renderer"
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
        print(f"product-orchestration-v106: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
