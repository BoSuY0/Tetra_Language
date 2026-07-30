#!/usr/bin/env python3
"""Publish Product Orchestration V22 with V1-003 validator ownership."""

from __future__ import annotations

import argparse
import copy
import hashlib
import importlib.util
import json
import os
from pathlib import Path
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V22 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V21_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v21.py"
V21_POINTER = "docs/contracts/release/v1-authority-manifest.v21.json"
V21_POINTER_SHA256 = (
    "1f3e6c561b39a93067e339d883b850f516d20a7e82c68581cdd8a70f3186ee88"
)
PROFILE_VALIDATOR = "tools/cmd/validate-v1-profiles"


def _load_v21_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v21", V21_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V21 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V21 = _load_v21_module()
_PHASE_PROJECTION = _V21._PHASE_PROJECTION

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v22.json",
    "docs/contracts/release/v1-roadmap-task-io.v22.json",
    "docs/contracts/release/v1-external-capabilities.v21.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v21.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v22.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v22.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v22.json",
    "docs/contracts/release/v1-roadmap-coverage.v22.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v21.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v21.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v21.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v20.json",
    "docs/plans/2026-07-30-tetra-v1-product-orchestration-v22-dependency-dag.md",
    "docs/contracts/release/v1-authority-manifest.v22.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V21_POINTER,
    "scripts/release/v1_0/product_orchestration_v21.py",
    "scripts/release/v1_0/validate-v1-roadmap-v21.py",
    "scripts/release/v1_0/product_orchestration_v22.py",
    "scripts/release/v1_0/validate-v1-roadmap-v22.py",
    "tools/scriptstest/release_v10/product_orchestration_v22_profile_validator_test.py",
    "docs/plans/2026-07-20-tetra-v1-single-agent-implementation-prompt.md",
)
JOURNAL = ".product-orchestration-v22-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V21.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V21._json_bytes(value, canonical=canonical)


def _canonical_bytes(value: Any) -> bytes:
    return json.dumps(
        value, ensure_ascii=False, sort_keys=True, separators=(",", ":")
    ).encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    value = json.loads((root / relative).read_text(encoding="utf-8"))
    if not isinstance(value, dict):
        raise ValidationFailure(f"JSON root is not an object: {relative}")
    return value


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        return {key: _replace(item) for key, item in value.items()}
    if isinstance(value, list):
        return [_replace(item) for item in value]
    if not isinstance(value, str):
        return value
    for old, new in _PATH_REPLACEMENTS.items():
        value = value.replace(old, new)
    return (
        value.replace("product-orchestration-v21", "product-orchestration-v22")
        .replace("tetra.v1.roadmap.task-graph.v21", "tetra.v1.roadmap.task-graph.v22")
        .replace("tetra.v1.roadmap.task-io.v21", "tetra.v1.roadmap.task-io.v22")
        .replace(
            "tetra.v1.external-capabilities.v20",
            "tetra.v1.external-capabilities.v21",
        )
        .replace(
            "tetra.v1.roadmap.evidence-contracts.v20",
            "tetra.v1.roadmap.evidence-contracts.v21",
        )
        .replace(
            "tetra.v1.roadmap.proof-registry.v21",
            "tetra.v1.roadmap.proof-registry.v22",
        )
        .replace(
            "tetra.v1.roadmap.proof-case-manifest.v21",
            "tetra.v1.roadmap.proof-case-manifest.v22",
        )
        .replace("tetra.v1.roadmap.coverage.v21", "tetra.v1.roadmap.coverage.v22")
        .replace(
            "tetra.v1.roadmap.local-output-contract-catalog.v20",
            "tetra.v1.roadmap.local-output-contract-catalog.v21",
        )
    )


def _v1_003_rows(generation: dict[str, Any]):
    graph = next(
        row for row in generation["task_graph"]["tasks"]
        if row["id"] == "V1-003"
    )
    task_io = next(
        row for row in generation["task_io"]["tasks"]
        if row["task_id"] == "V1-003"
    )
    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == "V1-003"
    )
    cases = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-003"
    )
    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == "V1-003"
    )
    return graph, task_io, proof, cases, evidence


def _tree_claim(proof: dict[str, Any]) -> dict[str, Any]:
    template = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "DECLARED_OUTPUT"
    )
    claim = copy.deepcopy(template)
    claim_id = "TASK.V1-003.OUTPUT." + hashlib.sha256(
        PROFILE_VALIDATOR.encode("utf-8")
    ).hexdigest()
    summary = (
        f"Exact declared output {PROFILE_VALIDATOR} is valid and producer-bound."
    )
    claim.update({
        "claim_id": claim_id,
        "summary": summary,
        "provenance_text_sha256": hashlib.sha256(
            summary.encode("utf-8")
        ).hexdigest(),
        "output_locator_ids": [PROFILE_VALIDATOR],
        "predicate_module_id": "DECLARED_TREE_OUTPUT_V1",
        "predicate_parameters": {
            "digest_rule": "canonical-tree-sha256",
            "locator": PROFILE_VALIDATOR,
            "producer_command_id": "V1-003.implementation_producer.0",
        },
    })
    return claim


def _tree_requirement(
    evidence: dict[str, Any],
    claim: dict[str, Any],
) -> dict[str, Any]:
    template = next(
        row for row in evidence["task_specific_requirements"]
        if row["pass_predicate"]["predicate_id"] == "DECLARED_JSON_OUTPUT_V1"
    )
    requirement = copy.deepcopy(template)
    parameters = copy.deepcopy(claim["predicate_parameters"])
    parameters_sha = hashlib.sha256(_canonical_bytes(parameters)).hexdigest()
    requirement.update({
        "id": "V1-003.claim-validator.4",
        "claim_id": claim["claim_id"],
        "claim_contract_sha256": hashlib.sha256(
            _canonical_bytes(claim)
        ).hexdigest(),
        "artifact_validators": [{
            "locator": PROFILE_VALIDATOR,
            "content_contract_kind": "TREE",
            "schema_id": None,
            "predicate_module_id": "DECLARED_TREE_OUTPUT_V1",
            "predicate_parameters_sha256": parameters_sha,
            "validator_command_id": "V1-003.domain_validator.0",
        }],
        "pass_predicate": {
            "predicate_id": "DECLARED_TREE_OUTPUT_V1",
            "predicate_parameters": parameters,
            "expected_verdict": "PASS",
            "producer_verdict_visible": False,
        },
    })
    return requirement


def _regenerate_u04_cases(
    proof: dict[str, Any],
    manifest: dict[str, Any],
    outputs: list[str],
) -> None:
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    family["selector_ids"] = outputs
    family["expected_expanded_case_count"] = (
        len(outputs) * len(family["operator_bindings"])
    )
    old = [
        row for row in manifest["cases"]
        if row["source_id"] == "U04-OUTPUT"
    ]
    templates = {
        row["mutation_operator_id"]: row
        for row in old[:len(family["operator_bindings"])]
    }
    retained = [
        row for row in manifest["cases"]
        if row["source_id"] != "U04-OUTPUT"
    ]
    expanded = []
    index = 0
    for selector in outputs:
        selector_sha = hashlib.sha256(selector.encode("utf-8")).hexdigest()
        for binding in family["operator_bindings"]:
            index += 1
            row = copy.deepcopy(templates[binding["mutation_operator_id"]])
            row.update({
                "case_id": (
                    f"V1-003.U04-OUTPUT.{index:06d}.{selector_sha}"
                ),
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
            })
            expanded.append(row)
    manifest["cases"] = sorted(
        [*retained, *expanded],
        key=lambda row: row["case_id"].encode("utf-8"),
    )
    for row in manifest["cases"]:
        row["evidence_output_locator_ids"] = list(outputs)


def _repair_v1_003_validator(generation: dict[str, Any]) -> None:
    graph, task_io, proof, cases, evidence = _v1_003_rows(generation)
    if PROFILE_VALIDATOR in task_io["declared_output_locators"]:
        raise ValidationFailure("V21 already owns the V1-003 profile validator")
    graph["authored_task_detail"]["files"].append(f"N:{PROFILE_VALIDATOR}")
    task_io["paths"].append({
        "locator": PROFILE_VALIDATOR,
        "kind": "directory",
        "role": "new",
        "scope": "recursive",
        "access": "write",
        "producer": "V1-003",
        "baseline_producer": None,
        "output_owner": "V1-003",
        "producer_closure": ["V1-003"],
        "baseline_state": "must_be_absent",
        "digest_rule": "canonical-tree-sha256",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    })
    evidence_output = "reports/v1_0/provenance/frozen-profiles.json"
    insert_at = task_io["declared_output_locators"].index(evidence_output)
    task_io["declared_output_locators"].insert(insert_at, PROFILE_VALIDATOR)
    task_io["command_output_edges"].insert(insert_at, {
        "locator": PROFILE_VALIDATOR,
        "producer_command_id": "V1-003.implementation_producer.0",
        "transform_index": 0,
        "publication_boundary": "PRIVATE_STAGE_BEFORE_INTEGRATION",
    })
    task_io["evidence_requirements"].insert(
        insert_at,
        f"Exact declared output {PROFILE_VALIDATOR} is valid and producer-bound.",
    )

    claim = _tree_claim(proof)
    aggregate_index = next(
        index for index, row in enumerate(proof["done_claims"])
        if row["claim_kind"] == "TASK_AGGREGATE"
    )
    proof["done_claims"].insert(aggregate_index, claim)
    aggregate = next(
        row for row in proof["done_claims"]
        if row["claim_kind"] == "TASK_AGGREGATE"
    )
    aggregate["output_locator_ids"].insert(
        aggregate["output_locator_ids"].index(evidence_output),
        PROFILE_VALIDATOR,
    )
    aggregate["predicate_parameters"]["required_claim_ids"].append(
        claim["claim_id"]
    )
    aggregate["predicate_parameters"]["required_claim_ids"].sort()

    evidence["claim_ids"].insert(
        evidence["claim_ids"].index(
            "TASK.V1-003.OUTPUT."
            + hashlib.sha256(evidence_output.encode()).hexdigest()
        ),
        claim["claim_id"],
    )
    evidence["validator_dispatch"]["artifact_contracts"].insert(
        evidence["validator_dispatch"]["artifact_contracts"].index(
            next(
                row
                for row in evidence["validator_dispatch"]["artifact_contracts"]
                if row["locator"] == evidence_output
            )
        ),
        {
            "locator": PROFILE_VALIDATOR,
            "content_contract_kind": "TREE",
            "schema_id": None,
            "predicate_module_id": "DECLARED_TREE_OUTPUT_V1",
            "predicate_parameters_sha256": hashlib.sha256(
                _canonical_bytes(claim["predicate_parameters"])
            ).hexdigest(),
            "validator_command_id": "V1-003.domain_validator.0",
        },
    )
    evidence["validator_dispatch"]["pass_predicate"][
        "required_claim_ids"
    ].append(claim["claim_id"])
    evidence["validator_dispatch"]["pass_predicate"][
        "required_claim_ids"
    ].sort()
    aggregate_requirement = next(
        row for row in evidence["task_specific_requirements"]
        if row["claim_id"] == "TASK.V1-003.DONE"
    )
    aggregate_requirement["id"] = "V1-003.claim-validator.5"
    requirement_index = evidence["task_specific_requirements"].index(
        aggregate_requirement
    )
    evidence["task_specific_requirements"].insert(
        requirement_index, _tree_requirement(evidence, claim)
    )
    aggregate_requirement["pass_predicate"]["predicate_parameters"][
        "required_claim_ids"
    ].append(claim["claim_id"])
    aggregate_requirement["pass_predicate"]["predicate_parameters"][
        "required_claim_ids"
    ].sort()

    _regenerate_u04_cases(
        proof, cases, task_io["declared_output_locators"]
    )


def _repair_local_output_catalog(generation: dict[str, Any]) -> None:
    _V21._V20._V19._repair_local_output_catalog(generation)
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v21",
        "generation": "product-orchestration-v22",
    })


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V21.load_generation(root)))
    generation["generation"] = "product-orchestration-v22"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v22",
        "generation": "product-orchestration-v22",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v22",
        "generation": "product-orchestration-v22",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v21"
    generation["evidence"]["schema"] = (
        "tetra.v1.roadmap.evidence-contracts.v21"
    )
    generation["proof_modules"]["schema"] = (
        "tetra.v1.roadmap.proof-registry.v22"
    )
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v22"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v22",
        "generation": "product-orchestration-v22",
    })
    _repair_v1_003_validator(generation)
    _repair_local_output_catalog(generation)
    _V21._recompute_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v24",
        "generation": "product-orchestration-v22",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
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


def _proof_ref_mismatches(generation: dict[str, Any]) -> list[str]:
    return _V21._proof_ref_mismatches(generation)


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V21_POINTER).read_bytes()).hexdigest() != (
        V21_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V21 predecessor drift")
    _V21.validate_generation(root, _V21.load_generation(root))
    if generation.get("generation") != "product-orchestration-v22":
        raise ValidationFailure("V22 generation identity mismatch")
    if generation["task_graph"].get("schema") != (
        "tetra.v1.roadmap.task-graph.v22"
    ):
        raise ValidationFailure("V22 task graph schema mismatch")
    if generation["task_io"].get("schema") != "tetra.v1.roadmap.task-io.v22":
        raise ValidationFailure("V22 task I/O schema mismatch")
    if _proof_ref_mismatches(generation):
        raise ValidationFailure("V22 proof-reference closure mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    for stale in (
        "v1-roadmap-task-graph.v21.json",
        "v1-roadmap-task-io.v21.json",
        "v1-roadmap-evidence-contracts.v20.json",
        "v1-roadmap-proof-modules.v21.json",
        "v1-roadmap-proof-cases.v21.json",
    ):
        if stale in encoded:
            raise ValidationFailure(f"stale V21 authority locator: {stale}")

    _, task_io, proof, cases, evidence = _v1_003_rows(generation)
    paths = [
        row for row in task_io["paths"]
        if row["locator"] == PROFILE_VALIDATOR
    ]
    if len(paths) != 1 or paths[0] != {
        "locator": PROFILE_VALIDATOR,
        "kind": "directory",
        "role": "new",
        "scope": "recursive",
        "access": "write",
        "producer": "V1-003",
        "baseline_producer": None,
        "output_owner": "V1-003",
        "producer_closure": ["V1-003"],
        "baseline_state": "must_be_absent",
        "digest_rule": "canonical-tree-sha256",
        "availability_phase": "implementation",
        "consumption_phase": "implementation",
    }:
        raise ValidationFailure("V1-003 profile-validator path ownership mismatch")
    if task_io["declared_output_locators"].count(PROFILE_VALIDATOR) != 1:
        raise ValidationFailure("V1-003 profile-validator output mismatch")
    claims = [
        row for row in proof["done_claims"]
        if row.get("output_locator_ids") == [PROFILE_VALIDATOR]
    ]
    if len(claims) != 1 or claims[0]["predicate_module_id"] != (
        "DECLARED_TREE_OUTPUT_V1"
    ):
        raise ValidationFailure("V1-003 profile-validator claim mismatch")
    artifacts = [
        row for row in evidence["validator_dispatch"]["artifact_contracts"]
        if row["locator"] == PROFILE_VALIDATOR
    ]
    if len(artifacts) != 1 or artifacts[0]["content_contract_kind"] != "TREE":
        raise ValidationFailure("V1-003 profile-validator evidence mismatch")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U04-OUTPUT"
    )
    profile_cases = [
        row for row in cases["cases"]
        if row["source_id"] == "U04-OUTPUT"
        and row["selector_id"] == PROFILE_VALIDATOR
    ]
    if (
        family["expected_expanded_case_count"] != 15
        or len(profile_cases) != 3
        or any(
            PROFILE_VALIDATOR not in row["evidence_output_locator_ids"]
            for row in cases["cases"]
        )
    ):
        raise ValidationFailure("V1-003 profile-validator failure closure mismatch")
    catalog = [
        row for row in generation["local_output_catalog"]["rows"]
        if row["task_id"] == "V1-003"
        and row["locator"] == PROFILE_VALIDATOR
    ]
    if len(catalog) != 1 or catalog[0]["content_contract_kind"] != "TREE":
        raise ValidationFailure("V1-003 profile-validator catalog mismatch")

    proof_rows = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    case_rows = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id, contract in proof_rows.items():
        manifest = case_rows[task_id]
        case_digest = _V21._V20._V19._case_manifest_digest(manifest)
        projected = copy.deepcopy(contract)
        contract_digest = projected.pop("proof_contract_sha256")
        if (
            manifest["expanded_case_manifest_sha256"] != case_digest
            or contract["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != _V21._V20._V19._task_digest(
                b"tetra.v1.roadmap.task-proof-contract.v1\0",
                task_id,
                projected,
            )
        ):
            raise ValidationFailure(f"{task_id} proof closure mismatch")
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidation = generation["invalidation"]
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
    ):
        raise ValidationFailure("V22 invalidation projection mismatch")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    _, task_io, _, _, _ = _v1_003_rows(generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["V1-003#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _V21._V20._V19.CAPABILITY_V2,
        ],
        "proof_ref_mismatch_count": len(_proof_ref_mismatches(generation)),
        "profile_validator_output_count": task_io[
            "declared_output_locators"
        ].count(PROFILE_VALIDATOR),
        "stale_native_receipts_reused": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V22 dependency projection\n\n"
        "V22 preserves the immutable Product V21 pointer and assigns the "
        "missing `tools/cmd/validate-v1-profiles` machine validator tree to "
        "V1-003 implementation ownership. Its output claim, evidence contract, "
        "local-output catalog and three deterministic output-mutation cases "
        "join the recomputed 146-task proof closure. No evidence artifact or "
        "toolchain lock is synthesized.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate((
        "task_graph",
        "task_io",
        "capabilities",
        "evidence",
        "proof_modules",
        "proof_cases",
        "invalidation",
        "coverage",
        "local_output_catalog",
    )):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key])
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v23",
        "generation": "product-orchestration-v22",
        "active_pointer": ACTIVE_POINTER,
        "entries": [{
            "path": path,
            "kind": "FILE",
            "authority_class": (
                "GENERATION_POINTER"
                if path == ACTIVE_POINTER
                else "CONTENT_AUTHORITY"
            ),
        } for path in registry_paths],
    })
    output_rows = [{
        "task_id": row["task_id"],
        "locator": row["locator"],
        "availability_phase": row["availability_phase"],
        "owner": row["task_id"],
    } for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({
        "schema": "tetra.v1.roadmap.output-content-registry.v21",
        "generation": "product-orchestration-v22",
        "rows": output_rows,
        "row_count": len(output_rows),
    })
    values[OUTPUT_ORDER[12]] = _appendix().encode("utf-8")
    source_rows = [{
        "path": path,
        "bytes_u64": str((root / path).stat().st_size),
        "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest(),
    } for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12]]
    closure_members = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v20",
        "generation": "product-orchestration-v22",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    })
    content_rows = [{
        "path": path,
        "bytes_u64": str(len(values[path])),
        "sha256": hashlib.sha256(values[path]).hexdigest(),
    } for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v22\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v25",
        "manifest_version": 22,
        "generation": "product-orchestration-v22",
        "active": True,
        "predecessor": {
            "path": V21_POINTER,
            "sha256": V21_POINTER_SHA256,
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
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V22 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(
        OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True
    ):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V22 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V22 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V22 active manifest is not canonical JSON")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    if not write:
        stale = [
            path
            for path, data in outputs.items()
            if not (root / path).is_file() or (root / path).read_bytes() != data
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V22 successor differs: " + ", ".join(stale)
            )
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {
            "mode": "check",
            "status": "current",
            "output_count": len(outputs),
        }

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V22 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(
        prefix=".product-orchestration-v22-stage-", dir=root
    ))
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
                (backups / str(index)).write_bytes(destination.read_bytes())
            destination.parent.mkdir(parents=True, exist_ok=True)
            os.replace(stage / "outputs" / path, destination)
            published.append(path)
        journal.unlink()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {
            "mode": "write",
            "status": "published",
            "output_count": len(outputs),
            "generation_sha256": json.loads(
                outputs[ACTIVE_POINTER]
            )["generation_sha256"],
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
        description="Product Orchestration V22 profile-validator renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (
        ValidationFailure,
        OSError,
        KeyError,
        TypeError,
        ValueError,
    ) as error:
        print(f"product-orchestration-v22: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
