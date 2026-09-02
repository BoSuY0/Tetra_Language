#!/usr/bin/env python3
"""Render V109 with executable V1-067 evidence-path authority."""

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
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V109 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V108_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v108.py"
V108_POINTER = "docs/contracts/release/v1-authority-manifest.v108.json"
V108_POINTER_SHA256 = (
    "04c89e2e43c407fec33584dae50d3f100ac119e7ae5f3f468a5e1388bc5b8b37"
)
V108_SOURCE_COMMIT = "bfa7891e7b26a87f31a0ff967d11e9b778063368"
SUCCESSOR_PATH = (
    "docs/architecture/actor_relation_evidence_authority_successor_v1.md"
)
CONTROLLER_PATH = "tools/internal/v1roadmapexec/controller/product.go"
SMOKE_PATH = "scripts/release/v1_0/actor-system-messages-linux-x64-smoke.sh"
VALIDATOR_PATH = "tools/cmd/validate-actor-system-messages"
REPAIR_ROWS = (
    ("file", SMOKE_PATH),
    ("directory", VALIDATOR_PATH),
)
REPAIR_ROWS_SHA256 = (
    "1e09761f0a761e90278c52dc088f13fdf2f36308371966144952b989fdf6f871"
)
TASK_ID = "V1-067"
SOURCE_PHASE_ID = "V1-067#implementation"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v109"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v109"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v109.json",
    "docs/contracts/release/v1-roadmap-task-io.v109.json",
    "docs/contracts/release/v1-external-capabilities.v108.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v108.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v109.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v109.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v111.json",
    "docs/contracts/release/v1-roadmap-coverage.v109.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v108.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v109.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v108.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v107.json",
    (
        "docs/plans/2026-08-25-tetra-v1-product-orchestration-v109-"
        "actor-relation-evidence-authority-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v109.json",
    "docs/contracts/release/v1-authority-manifest.v109.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V109_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v109_actor_relation_evidence_authority_"
    "successor_test.py"
)
SOURCE_PATHS = tuple(
    sorted(
        (
            V108_POINTER,
            "scripts/release/v1_0/product_orchestration_v108.py",
            "scripts/release/v1_0/validate-v1-roadmap-v108.py",
            (
                "tools/scriptstest/release_v10/"
                "product_orchestration_v108_implementation_output_"
                "availability_successor_test.py"
            ),
            "scripts/release/v1_0/product_orchestration_v109.py",
            "scripts/release/v1_0/validate-v1-roadmap-v109.py",
            V109_TEST_PATH,
            CONTROLLER_PATH,
            SUCCESSOR_PATH,
            "docs/architecture/actor_relations_supervision_v1.md",
            "docs/release/v1_0/technical_decision_ledger.md",
        )
    )
)
JOURNAL = ".product-orchestration-v109-transaction.json"


def _load_v108_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v108_for_v109", V108_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V108 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V108 = _load_v108_module()
_BASE = _V108._BASE
_V106 = _V108._V107._V106
_PHASE_PROJECTION = _V108._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V108.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V108_GENERATION_CACHE: dict[str, Any] | None = None
_V108_GENERATION_ROOT: Path | None = None
_V109_GENERATION_CACHE: dict[str, Any] | None = None
_V109_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V108._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V108._load(root, relative)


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
        ("product-orchestration-v108", "product-orchestration-v109"),
        ("tetra.v1.roadmap.task-graph.v108", "tetra.v1.roadmap.task-graph.v109"),
        ("tetra.v1.roadmap.task-io.v108", "tetra.v1.roadmap.task-io.v109"),
        ("tetra.v1.external-capabilities.v107", "tetra.v1.external-capabilities.v108"),
        (
            "tetra.v1.roadmap.evidence-contracts.v107",
            "tetra.v1.roadmap.evidence-contracts.v108",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v108",
            "tetra.v1.roadmap.proof-registry.v109",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v108",
            "tetra.v1.roadmap.proof-case-manifest.v109",
        ),
        ("tetra.v1.roadmap.proof-cases.v108", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v110", "tetra.v1.invalidation-graph.v111"),
        ("tetra.v1.roadmap.coverage.v108", "tetra.v1.roadmap.coverage.v109"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v107",
            "tetra.v1.roadmap.local-output-contract-catalog.v108",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v108",
            "tetra.v1.roadmap-authority-registry.v109",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v107",
            "tetra.v1.roadmap.output-content-registry.v108",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v106",
            "tetra.v1.roadmap.generation-closure.v107",
        ),
        ("tetra.v1.authority-manifest.v108", "tetra.v1.authority-manifest.v109"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS:
        raise ValidationFailure("V109 source inventory is not sorted")
    if len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V109 source inventory has duplicate paths")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path
            or "\\" in path
            or pure.is_absolute()
            or ".." in pure.parts
            or str(pure) != path
            or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V109 source path is invalid: {path}")


def _path_set_digest() -> str:
    payload = "".join(path + "\n" for path in SOURCE_PATHS).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v109-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode("utf-8"))
        digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _repair_rows_digest() -> str:
    payload = "".join(
        f"{kind}\t{locator}\n" for kind, locator in REPAIR_ROWS
    ).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def validate_v108_snapshot(root: Path) -> None:
    global _V108_GENERATION_CACHE, _V108_GENERATION_ROOT
    root = root.resolve(strict=True)
    digest = hashlib.sha256((root / V108_POINTER).read_bytes()).hexdigest()
    if digest != V108_POINTER_SHA256:
        raise ValidationFailure("immutable Product V108 predecessor drift")
    if _V108_GENERATION_CACHE is not None and _V108_GENERATION_ROOT == root:
        return
    generation = _V108.load_generation(root)
    _V108.validate_generation(root, generation)
    _V108_GENERATION_CACHE = generation
    _V108_GENERATION_ROOT = root


def load_v108_generation(root: Path) -> dict[str, Any]:
    validate_v108_snapshot(root)
    if _V108_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V108 predecessor is absent")
    return copy.deepcopy(_V108_GENERATION_CACHE)


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _graph_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(
        row for row in container["proof_contracts"] if row["task_id"] == task_id
    )


def _extract_projection(text: str, marker: str) -> str:
    begin = f"<!-- BEGIN {marker} -->\n```text\n"
    end = f"```\n<!-- END {marker} -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure(f"V109 decision projection is absent: {marker}")
    return text.split(begin, 1)[1].split(end, 1)[0]


def _normative_projection() -> str:
    return "\n".join(
        (
            "schema=tetra.v1.actor-relation-evidence-authority-successor.v1",
            "decision=ADR-ACTOR-RELATION-EVIDENCE-AUTHORITY-SUCCESSOR-V1",
            "status=ACTIVE_NORMATIVE_SUCCESSOR",
            "owner=V1-100",
            f"predecessor_manifest={V108_POINTER}",
            f"predecessor_sha256={V108_POINTER_SHA256}",
            f"predecessor_source_commit={V108_SOURCE_COMMIT}",
            f"affected_task={TASK_ID}",
            f"affected_phase={SOURCE_PHASE_ID}",
            f"repair_output_count={len(REPAIR_ROWS)}",
            "repair_output_serialization=kind<TAB>locator<LF>",
            f"repair_output_set_sha256={REPAIR_ROWS_SHA256}",
            "access_change=read->read_write",
            f"output_owner_change=null->{TASK_ID}",
            f"producer_closure_change=add:{TASK_ID}",
            "role_change=existing_read->existing_modify",
            (
                "implementation_edge_change=add:"
                f"{TASK_ID}.implementation_producer.0"
            ),
            "publication_boundary=PRIVATE_STAGE_BEFORE_INTEGRATION",
            "focused_command_change=NONE",
            "integration_argv_change=NONE",
            "external_publication_authorized=false",
            "",
        )
    )


def _repair_rows_projection() -> str:
    return "".join(
        f"{kind}\t{locator}\n" for kind, locator in REPAIR_ROWS
    )


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256:
        raise ValidationFailure("V109 repair-row digest drifted")
    predecessor = load_v108_generation(root)
    task = _io_task(predecessor["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for kind, locator in REPAIR_ROWS:
        row = paths.get(locator)
        if (
            row is None
            or row.get("kind") != kind
            or row.get("access") != "read"
            or row.get("role") not in ("existing_read", "generated")
            or row.get("output_owner") is not None
            or row.get("availability_phase") != "implementation"
        ):
            raise ValidationFailure(f"V108 repair precondition drifted: {locator}")
    integration = next(
        row for row in task["commands"] if row["id"] == f"{TASK_ID}.integration.0"
    )
    if integration["argv"] != ["bash", SMOKE_PATH, "${TETRA_REPORT}"]:
        raise ValidationFailure("V108 V1-067 integration mismatch disappeared")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    if (
        _extract_projection(
            text, "ACTOR_RELATION_EVIDENCE_AUTHORITY_SUCCESSOR_V1"
        )
        != _normative_projection()
    ):
        raise ValidationFailure("V109 normative successor projection drifted")
    if (
        _extract_projection(
            text, "ACTOR_RELATION_EVIDENCE_AUTHORITY_REPAIR_ROWS_V1"
        )
        != _repair_rows_projection()
    ):
        raise ValidationFailure("V109 repair-row projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _repair_task_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for kind, locator in REPAIR_ROWS:
        row = paths[locator]
        row["access"] = "read_write"
        row["output_owner"] = TASK_ID
        row["role"] = "existing_modify"
        row["producer_closure"] = sorted(
            set((*row.get("producer_closure", []), TASK_ID))
        )
        task["declared_output_locators"].append(locator)
        task["command_output_edges"].append(
            {
                "locator": locator,
                "producer_command_id": f"{TASK_ID}.implementation_producer.0",
                "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
                "transform_index": 0,
            }
        )
        task["evidence_requirements"].append(
            f"Exact declared output {locator} is valid and producer-bound."
        )
        generation["local_output_catalog"]["rows"].append(
            {
                "availability_phase": "implementation",
                "content_contract_kind": "TREE" if kind == "directory" else "BYTES",
                "locator": locator,
                "locator_kind": "LOCAL_TREE" if kind == "directory" else "LOCAL_FILE",
                "schema_id": None,
                "task_id": TASK_ID,
            }
        )
    task["declared_output_locators"] = sorted(task["declared_output_locators"])
    task["command_output_edges"].sort(key=lambda row: row["locator"])
    task["evidence_requirements"].sort()
    task["negative_tests"].append(
        "Require the V1-067 report integration and actor-system validator to "
        "be task-owned implementation outputs; reject a positional-report "
        "mismatch or a non-affine monitor surface."
    )
    generation["local_output_catalog"]["rows"].sort(
        key=lambda row: (row["task_id"], row["locator"])
    )
    _repair_output_evidence_contract(generation)


def _output_claim(
    template: dict[str, Any],
    locator: str,
    kind: str,
    read_inputs: list[str],
) -> dict[str, Any]:
    producer = f"{TASK_ID}.implementation_producer.0"
    summary = f"Exact declared output {locator} is valid and producer-bound."
    module = (
        "DECLARED_TREE_OUTPUT_V1"
        if kind == "directory"
        else "DECLARED_BYTES_OUTPUT_V1"
    )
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
            "producer_command_ids": [producer],
            "input_locator_ids": copy.deepcopy(read_inputs),
            "output_locator_ids": [locator],
            "predicate_module_id": module,
            "predicate_parameters": {
                "digest_rule": (
                    "canonical-tree-sha256"
                    if kind == "directory"
                    else "sha256-exact-bytes"
                ),
                "locator": locator,
                "producer_command_id": producer,
            },
        }
    )
    return claim


def _artifact_for_claim(claim: dict[str, Any]) -> dict[str, Any]:
    module = claim["predicate_module_id"]
    content_kind = {
        "DECLARED_TREE_OUTPUT_V1": "TREE",
        "DECLARED_BYTES_OUTPUT_V1": "BYTES",
        "DECLARED_JSON_OUTPUT_V1": "JSON",
        "DECLARED_EVIDENCE_ENVELOPE_V1": "EVIDENCE_ENVELOPE",
    }[module]
    if module == "DECLARED_JSON_OUTPUT_V1":
        schema_id = claim["predicate_parameters"]["schema_id"]
    elif module == "DECLARED_EVIDENCE_ENVELOPE_V1":
        schema_id = "tetra.release.evidence-envelope.v1"
    else:
        schema_id = None
    parameters = claim["predicate_parameters"]
    return {
        "locator": claim["output_locator_ids"][0],
        "content_contract_kind": content_kind,
        "schema_id": schema_id,
        "predicate_module_id": module,
        "predicate_parameters_sha256": hashlib.sha256(
            _json_bytes(parameters, canonical=True)
        ).hexdigest(),
        "validator_command_id": f"{TASK_ID}.domain_validator.0",
    }


def _repair_output_evidence_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    outputs = task["declared_output_locators"]
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"]
    )
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    evidence = next(
        row
        for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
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
    templates = {
        row["predicate_module_id"]: row for row in claims_by_locator.values()
    }
    for kind, locator in REPAIR_ROWS:
        module = (
            "DECLARED_TREE_OUTPUT_V1"
            if kind == "directory"
            else "DECLARED_BYTES_OUTPUT_V1"
        )
        claims_by_locator[locator] = _output_claim(
            templates[module], locator, kind, read_inputs
        )
    for claim in claims_by_locator.values():
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
    if set(claims_by_locator) != set(outputs):
        raise ValidationFailure("V109 V1-067 output-claim closure is incomplete")
    claims = [claims_by_locator[locator] for locator in outputs]
    aggregate = copy.deepcopy(
        next(
            row
            for row in proof["done_claims"]
            if row["claim_kind"] == "TASK_AGGREGATE"
        )
    )
    aggregate["input_locator_ids"] = copy.deepcopy(read_inputs)
    aggregate["output_locator_ids"] = copy.deepcopy(outputs)
    aggregate["producer_command_ids"] = sorted(
        {
            command_id
            for claim in claims
            for command_id in claim["producer_command_ids"]
        }
    )
    aggregate["predicate_parameters"]["required_claim_ids"] = sorted(
        claim["claim_id"] for claim in claims
    )
    proof["done_claims"] = [*claims, aggregate]
    output_family = next(
        row
        for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    _V106._regenerate_output_family_cases(
        TASK_ID, output_family, manifest, outputs
    )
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
        artifact = _artifact_for_claim(claim)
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
    evidence["task_specific_requirements"] = requirements
    dispatch = evidence["validator_dispatch"]
    dispatch["artifact_contracts"] = artifacts
    dispatch["pass_predicate"]["required_claim_ids"] = copy.deepcopy(
        evidence["claim_ids"]
    )


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v109"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v109",
        "task_io": "tetra.v1.roadmap.task-io.v109",
        "capabilities": "tetra.v1.external-capabilities.v108",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v108",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v109",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v109",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v108"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v109"}
        )


def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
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
        "generation": "product-orchestration-v109",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "ACTOR_RELATION_EVIDENCE_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": [SOURCE_PHASE_ID],
        "next_ready_phase_id": SOURCE_PHASE_ID,
        "reason": "ACTOR_RELATION_EVIDENCE_COMMAND_AUTHORITY_CONTRADICTION",
        "observed_failure_codes": [
            "POSITIONAL_REPORT_ARGUMENT_REJECTED",
            "AFFINE_MONITOR_VALIDATOR_STALE",
            "READ_ONLY_INPUT_REQUIRES_IMPLEMENTATION_WRITE",
        ],
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [
            f"{TASK_ID}.tdd.2",
            f"{TASK_ID}.integration.0",
        ],
        "mismatched_output_locators": [locator for _, locator in REPAIR_ROWS],
        "mismatched_output_rows": [
            {"task_id": TASK_ID, "locator": locator}
            for _, locator in REPAIR_ROWS
        ],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V108_SOURCE_COMMIT,
        "predecessor_authority_sha256": V108_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "implementation_producer_change": "ADD_TWO_LOCAL_OUTPUT_EDGES",
        "output_owner_change": f"ADD_{TASK_ID}",
        "consumption_phase_change": "NONE",
        "evidence_producer_change": "NONE",
        "publication_boundary_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [locator for _, locator in REPAIR_ROWS],
        "added_environment_bindings": [],
        "focused_command_change": "NONE",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "task_io_path_access",
            "task_io_path_output_owner",
            "task_io_path_producer_closure",
            "task_io_declared_outputs",
            "task_io_implementation_output_edges",
            "local_output_catalog_rows",
        ],
        "repair_output_count": len(REPAIR_ROWS),
        "repair_output_set_sha256": REPAIR_ROWS_SHA256,
        "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    predecessor = load_v108_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    _set_generation_identity(generation)
    _repair_task_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(
        generation["proof_cases"]
    )
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V109 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _V108._descendants(nodes, edges, order, SOURCE_PHASE_ID)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v111",
        "generation": "product-orchestration-v109",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(
            root, invalidated
        ),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update(
        {
            "authority_repair_owner_task_id": "V1-100",
            "authority_repair_ready_phase_id": SOURCE_PHASE_ID,
            "authority_repair_root_phase_ids": [SOURCE_PHASE_ID],
            "predecessor_authority_sha256": V108_POINTER_SHA256,
            "prior_bootstrap_trust_reusable": True,
            "prior_product_implementation_reusable_outside_invalidation": True,
            "prior_product_evidence_reusable": False,
        }
    )
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V109_GENERATION_CACHE, _V109_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V109_GENERATION_CACHE is None or _V109_GENERATION_ROOT != root:
        _V109_GENERATION_CACHE = _build_generation_uncached(root)
        _V109_GENERATION_ROOT = root
    return copy.deepcopy(_V109_GENERATION_CACHE)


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


def _validate_repair(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    catalog = {
        (row["task_id"], row["locator"]): row
        for row in generation["local_output_catalog"]["rows"]
    }
    for kind, locator in REPAIR_ROWS:
        row = paths[locator]
        edge = next(
            item
            for item in task["command_output_edges"]
            if item["locator"] == locator
        )
        catalog_row = catalog[(TASK_ID, locator)]
        if (
            row.get("kind") != kind
            or row.get("access") != "read_write"
            or row.get("output_owner") != TASK_ID
            or TASK_ID not in row.get("producer_closure", [])
            or row.get("role") != "existing_modify"
            or row.get("availability_phase") != "implementation"
            or locator not in task["declared_output_locators"]
            or edge.get("producer_command_id")
            != f"{TASK_ID}.implementation_producer.0"
            or edge.get("publication_boundary")
            != "PRIVATE_STAGE_BEFORE_INTEGRATION"
            or catalog_row.get("availability_phase") != "implementation"
        ):
            raise ValidationFailure(f"V109 repair drifted: {locator}")
    incompatible = _V108._controller_incompatible_edges(generation["task_io"])
    if incompatible:
        raise ValidationFailure("V109 retains a controller-incompatible output")
    task_key = (
        _graph_task(generation["task_graph"], TASK_ID)["execution_epoch"],
        _graph_task(generation["task_graph"], TASK_ID)["unified_barrier"],
        _graph_task(generation["task_graph"], TASK_ID)["lane_rank"],
    )
    if task_key != (1, 32, 28):
        raise ValidationFailure("V109 V1-067 canonical key drifted")


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V109 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V109 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V109 {key} digest closure drifted")
    predecessor = load_v108_generation(ROOT)
    prior_manifest = next(
        row
        for row in predecessor["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    current_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    if (
        len(current_manifest["cases"]) != len(prior_manifest["cases"]) + 6
        or generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + 6
    ):
        raise ValidationFailure("V109 proof-case cardinality drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V108_POINTER).read_bytes()).hexdigest() != (
        V108_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V108 predecessor drift")
    if generation.get("generation") != "product-orchestration-v109":
        raise ValidationFailure("V109 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v109",
        "task_io": "tetra.v1.roadmap.task-io.v109",
        "capabilities": "tetra.v1.external-capabilities.v108",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v108",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v109",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v109",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v108"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V109 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v109":
            raise ValidationFailure(f"V109 {key} generation mismatch")
    _validate_repair(generation)
    _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _V108._descendants(nodes, edges, order, SOURCE_PHASE_ID)
    invalidation = generation["invalidation"]
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v111"
        or invalidation.get("generation") != "product-orchestration-v109"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or invalidation.get("authority_successor_invalidation")
        != _successor_invalidation(root, invalidated)
    ):
        raise ValidationFailure("V109 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row
        for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v109"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V109 scoped proof registry drifted")
    if generation != _build_generation(root):
        raise ValidationFailure("V109 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    return {
        "ready_phase_count": 1,
        "next_ready_phase": SOURCE_PHASE_ID,
        "repository_local_phase_ids": [SOURCE_PHASE_ID],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_067_expanded_proof_case_count": proof["expanded_case_count"],
        "expanded_proof_case_count": generation["proof_cases"][
            "expanded_case_count"
        ],
        "repair_output_count": len(REPAIR_ROWS),
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "external_publication_authorized": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V109 actor relation evidence repair\n\n"
        "V109 preserves immutable V108. It makes the V1-067 report smoke and\n"
        "actor-system validator task-owned implementation outputs. This repair\n"
        "keeps the focused commands and integration argv unchanged. V1-067 is\n"
        "the next canonical repository-local implementation phase. This\n"
        "successor does not authorize external publication.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    keys = (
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
    for index, key in enumerate(keys):
        values[OUTPUT_ORDER[index]] = _json_bytes(
            generation[key], canonical=True
        )
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap-authority-registry.v109",
            "generation": "product-orchestration-v109",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v108",
            "generation": "product-orchestration-v109",
            "rows": output_rows,
            "row_count": len(output_rows),
        },
        canonical=True,
    )
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(
        generation["scoped_proof_cases"], canonical=True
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
            "schema": "tetra.v1.roadmap.generation-closure.v107",
            "generation": "product-orchestration-v109",
            "members": closure_members,
            "member_count": len(closure_members),
            "source_rows": source_rows,
            "source_row_count": len(source_rows),
        },
        canonical=True,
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
        b"tetra-product-orchestration-v109\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v109",
            "manifest_version": 109,
            "generation": "product-orchestration-v109",
            "active": True,
            "predecessor": {
                "path": V108_POINTER,
                "sha256": V108_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V109 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V109 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V109 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        expected = {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"V109 renderer source binding drift: {path}")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V108._matches_output(path, expected)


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
                "authoritative V109 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V109 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v109-stage-", dir=root)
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
                "published V109 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V109 actor-relation evidence renderer"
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
        print(f"product-orchestration-v109: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
