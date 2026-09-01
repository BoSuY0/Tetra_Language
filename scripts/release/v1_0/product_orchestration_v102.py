#!/usr/bin/env python3
"""Publish V102 with strict canonical JSON authority bytes."""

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
    """The V102 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V101_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v101.py"
V101_POINTER = "docs/contracts/release/v1-authority-manifest.v101.json"
V101_POINTER_SHA256 = (
    "a105ac9ee27918d48cf37a8f703eb2cccde69936d853789e79a2a718b481cd93"
)
V101_SOURCE_COMMIT = "073467aeefe61b2e95353ac7f842512a7b81ecae"
TASK_ID = "V1-002"
SOURCE_PHASE = "V1-002#implementation"
NEXT_READY_PHASE = "V1-002#implementation"
CONTROLLER_PATH = "tools/internal/v1roadmapexec/controller/product.go"
DOMAIN_VALIDATOR_PATH = "tools/cmd/validate-task-domain/main.go"
SUCCESSOR_PATH = "docs/architecture/v1_roadmap_canonical_json_successor_v1.md"
V101_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v101_filesystem_kind_successor_test.py"
)
V102_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v102_canonical_json_successor_test.py"
)
V1_002_JSON_PATHS = (
    "docs/contracts/release/canonical-paths.schema.json",
    "docs/contracts/release/canonical-paths.v1.json",
    "docs/contracts/release/v1-scope.schema.json",
    "docs/contracts/release/v1-scope.v1.json",
    "docs/generated/manifest.json",
)
V1_002_JSON_PATHS_SHA256 = (
    "6443bf0416781f332db118fad7723d9268d8559f6a652049f9252ac9c3b19d73"
)
V101_NONCANONICAL_OUTPUTS = (
    "docs/contracts/release/v1-roadmap-task-graph.v101.json",
    "docs/contracts/release/v1-roadmap-task-io.v101.json",
    "docs/contracts/release/v1-external-capabilities.v100.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v100.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v101.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v101.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v103.json",
    "docs/contracts/release/v1-roadmap-coverage.v101.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v100.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v101.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v100.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v99.json",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v101.json",
)
V101_NONCANONICAL_OUTPUTS_SHA256 = (
    "8aeb367b9d90d38e418d342ddf9320124acac3907c90f11ce565b2cc56ccfcb2"
)
NEGATIVE_ROW = (
    "Reject any Product Orchestration JSON authority member or declared "
    "V1-002 JSON output whose bytes differ from strict RFC 8785 canonical JSON."
)
NORMATIVE_PROJECTION = """\
schema=tetra.v1.roadmap-canonical-json-successor.v1
decision=ADR-V1-ROADMAP-CANONICAL-JSON-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
predecessor_manifest=docs/contracts/release/v1-authority-manifest.v101.json
predecessor_sha256=a105ac9ee27918d48cf37a8f703eb2cccde69936d853789e79a2a718b481cd93
predecessor_source_commit=073467aeefe61b2e95353ac7f842512a7b81ecae
predecessor_noncanonical_authority_json_count=13
predecessor_noncanonical_authority_json_set_sha256=8aeb367b9d90d38e418d342ddf9320124acac3907c90f11ce565b2cc56ccfcb2
v1_002_canonicalized_source_json_count=5
v1_002_canonicalized_source_json_set_sha256=6443bf0416781f332db118fad7723d9268d8559f6a652049f9252ac9c3b19d73
authority_json_serialization=STRICT_RFC8785
invalidation_root_count=1
invalidated_phase_count=252
next_ready_phase=V1-002#implementation
changed_fields=authority_json_serialization,v1_002_negative_contract
locator_change=NONE
access_change=NONE
producer_change=NONE
output_owner_change=NONE
availability_phase_change=NONE
consumption_phase_change=NONE
prior_bootstrap_trust_reusable=true
prior_product_implementation_reusable_outside_invalidation=true
prior_product_evidence_reusable=false
"""

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v102"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v102"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v102.json",
    "docs/contracts/release/v1-roadmap-task-io.v102.json",
    "docs/contracts/release/v1-external-capabilities.v101.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v101.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v102.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v102.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v104.json",
    "docs/contracts/release/v1-roadmap-coverage.v102.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v101.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v102.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v101.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v100.json",
    (
        "docs/plans/2026-08-23-tetra-v1-product-orchestration-v102-"
        "canonical-json-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v102.json",
    "docs/contracts/release/v1-authority-manifest.v102.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V101_POINTER,
    "scripts/release/v1_0/product_orchestration_v101.py",
    "scripts/release/v1_0/validate-v1-roadmap-v101.py",
    V101_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v102.py",
    "scripts/release/v1_0/validate-v1-roadmap-v102.py",
    V102_TEST_PATH,
    CONTROLLER_PATH,
    DOMAIN_VALIDATOR_PATH,
    *V1_002_JSON_PATHS,
    "docs/release/v1_0/technical_decision_ledger.md",
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v102-transaction.json"


def _load_v101_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v101_for_v102", V101_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V101 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V101 = _load_v101_module()
_BASE = _V101._BASE
_PHASE_PROJECTION = _V101._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V101.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
_V101_GENERATION_CACHE: dict[str, Any] | None = None
_V101_GENERATION_ROOT: Path | None = None
_V102_GENERATION_CACHE: dict[str, Any] | None = None
_V102_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V101._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V101._load(root, relative)


def validate_v101_snapshot(root: Path) -> None:
    global _V101_GENERATION_CACHE, _V101_GENERATION_ROOT
    root = root.resolve(strict=True)
    digest = hashlib.sha256((root / V101_POINTER).read_bytes()).hexdigest()
    if digest != V101_POINTER_SHA256:
        raise ValidationFailure("immutable Product V101 predecessor drift")
    if _V101_GENERATION_CACHE is not None and _V101_GENERATION_ROOT == root:
        return
    generation = _V101.load_generation(root)
    _V101.validate_generation(root, generation)
    _V101_GENERATION_CACHE = generation
    _V101_GENERATION_ROOT = root


def load_v101_generation(root: Path) -> dict[str, Any]:
    validate_v101_snapshot(root)
    if _V101_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V101 predecessor is absent")
    return copy.deepcopy(_V101_GENERATION_CACHE)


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
        ("product-orchestration-v101", "product-orchestration-v102"),
        ("tetra.v1.roadmap.task-graph.v101", "tetra.v1.roadmap.task-graph.v102"),
        ("tetra.v1.roadmap.task-io.v101", "tetra.v1.roadmap.task-io.v102"),
        ("tetra.v1.external-capabilities.v100", "tetra.v1.external-capabilities.v101"),
        (
            "tetra.v1.roadmap.evidence-contracts.v100",
            "tetra.v1.roadmap.evidence-contracts.v101",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v101",
            "tetra.v1.roadmap.proof-registry.v102",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v101",
            "tetra.v1.roadmap.proof-case-manifest.v102",
        ),
        ("tetra.v1.roadmap.proof-cases.v101", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v103", "tetra.v1.invalidation-graph.v104"),
        ("tetra.v1.roadmap.coverage.v101", "tetra.v1.roadmap.coverage.v102"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v100",
            "tetra.v1.roadmap.local-output-contract-catalog.v101",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v101",
            "tetra.v1.roadmap-authority-registry.v102",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v100",
            "tetra.v1.roadmap.output-content-registry.v101",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v99",
            "tetra.v1.roadmap.generation-closure.v100",
        ),
        ("tetra.v1.authority-manifest.v101", "tetra.v1.authority-manifest.v102"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == task_id)


def _proof_contract(container: dict[str, Any], task_id: str) -> dict[str, Any]:
    return next(row for row in container["proof_contracts"] if row["task_id"] == task_id)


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


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V101._descendants(nodes, edges, order, source)


def _path_set_digest(paths: tuple[str, ...]) -> str:
    payload = "".join(path + "\n" for path in paths).encode("utf-8")
    return hashlib.sha256(payload).hexdigest()


def _canonical_file_bytes(path: Path) -> bytes:
    value = json.loads(path.read_bytes())
    return _json_bytes(value, canonical=True)


def _validate_v101_json_defect(root: Path) -> None:
    if (
        _path_set_digest(V101_NONCANONICAL_OUTPUTS)
        != V101_NONCANONICAL_OUTPUTS_SHA256
        or _path_set_digest(V1_002_JSON_PATHS) != V1_002_JSON_PATHS_SHA256
    ):
        raise ValidationFailure("V102 canonical JSON path set digest drifted")
    observed = []
    for path in _V101.OUTPUT_ORDER:
        target = root / path
        try:
            canonical = _canonical_file_bytes(target)
        except json.JSONDecodeError:
            continue
        if target.read_bytes() != canonical:
            observed.append(path)
    if tuple(observed) != V101_NONCANONICAL_OUTPUTS:
        raise ValidationFailure("V101 noncanonical authority JSON set is not exact")
    for path in V1_002_JSON_PATHS:
        target = root / path
        if target.read_bytes() != _canonical_file_bytes(target):
            raise ValidationFailure(f"V1-002 source JSON is not canonical: {path}")


def validate_canonical_json_successor(
    root: Path, payload: str | None = None
) -> None:
    validator = (root / DOMAIN_VALIDATOR_PATH).read_text(encoding="utf-8")
    if (
        "is not strict canonical JSON" not in validator
        or "bytes.Equal(raw, jcs)" not in validator
    ):
        raise ValidationFailure("V1-002 strict JSON domain boundary drifted")
    load_v101_generation(root)
    _validate_v101_json_defect(root)
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = "<!-- BEGIN V1_ROADMAP_CANONICAL_JSON_SUCCESSOR_V1 -->\n```text\n"
    end = "```\n<!-- END V1_ROADMAP_CANONICAL_JSON_SUCCESSOR_V1 -->"
    if text == NORMATIVE_PROJECTION:
        projection = text
    elif text.count(begin) == 1 and text.count(end) == 1:
        projection = text.split(begin, 1)[1].split(end, 1)[0]
    else:
        raise ValidationFailure("V102 canonical JSON successor projection is absent")
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V102 canonical JSON successor projection drifted")


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_canonical_json_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def _repair_canonical_json_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"], TASK_ID)
    if NEGATIVE_ROW in task["negative_tests"]:
        raise ValidationFailure("V101 unexpectedly contains the V102 negative row")
    task["negative_tests"].append(NEGATIVE_ROW)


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
        "generation": "product-orchestration-v102",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _successor_invalidation(invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "V1_ROADMAP_CANONICAL_JSON_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE,
        "source_phase_ids": [SOURCE_PHASE],
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_ROADMAP_STRICT_CANONICAL_JSON_CONTRADICTION",
        "observed_failure_codes": [
            "TASK_DOMAIN_RULE_REJECTED",
            "ARTIFACT_IS_NOT_STRICT_CANONICAL_JSON",
        ],
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": list(V101_NONCANONICAL_OUTPUTS),
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V101_SOURCE_COMMIT,
        "locator_change": "NONE",
        "access_change": "NONE",
        "producer_change": "NONE",
        "output_owner_change": "NONE",
        "availability_phase_change": "NONE",
        "consumption_phase_change": "NONE",
        "added_input_locators": [],
        "added_output_locators": [],
        "added_environment_bindings": [],
        "focused_command_change": "NONE",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "authority_json_serialization",
            "v1_002_strict_canonical_json_negative_contract",
        ],
        "repaired_authority_json_count": len(V101_NONCANONICAL_OUTPUTS),
        "repaired_authority_json_set_sha256": (
            V101_NONCANONICAL_OUTPUTS_SHA256
        ),
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    predecessor = load_v101_generation(root)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v102"
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v102",
        "task_io": "tetra.v1.roadmap.task-io.v102",
        "capabilities": "tetra.v1.external-capabilities.v101",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v101",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v102",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v102",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v101"
        ),
    }
    for key, schema in schemas.items():
        generation[key].update({
            "schema": schema,
            "generation": "product-orchestration-v102",
        })
    _repair_canonical_json_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V102 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    if len(invalidated) != 252 or invalidated[0] != NEXT_READY_PHASE:
        raise ValidationFailure("V102 canonical JSON invalidation closure drifted")
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v104",
        "generation": "product-orchestration-v102",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(invalidated),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": [SOURCE_PHASE],
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V102_GENERATION_CACHE, _V102_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V102_GENERATION_CACHE is None or _V102_GENERATION_ROOT != root:
        _V102_GENERATION_CACHE = _build_generation_uncached(root)
        _V102_GENERATION_ROOT = root
    return copy.deepcopy(_V102_GENERATION_CACHE)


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


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V102 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V102 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V102 {key} digest closure drifted")
    predecessor = load_v101_generation(root)
    old_manifests = {
        row["task_id"]: row
        for row in predecessor["proof_cases"]["task_case_manifests"]
    }
    current_manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task_id, manifest in current_manifests.items():
        if len(manifest["cases"]) != len(old_manifests[task_id]["cases"]):
            raise ValidationFailure(f"V102 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"]
    ):
        raise ValidationFailure("V102 global proof-case cardinality drifted")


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
        raise ValidationFailure("WK-EXE-02 V102 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        mutation = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if mutation["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V102 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V102 product runner owner path drifted"
            )


def _validate_scoped_registry(generation: dict[str, Any]) -> None:
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        generation["proof_cases"].get("schema") != GLOBAL_SCHEMA
        or scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v102"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V102 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V102 proof input binding drifted: {locator}")
    command = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_path = command["argv"][command["argv"].index("--proof-cases") + 1]
    if proof_path != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V102 V1-023I command lost scoped registry")


def _validate_canonical_json_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_canonical_json_successor(root)
    predecessor = _replace(copy.deepcopy(load_v101_generation(root)))
    expected = copy.deepcopy(predecessor)
    _repair_canonical_json_contract(expected)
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
    ):
        if generation[key] != expected[key]:
            raise ValidationFailure(
                f"V102 canonical JSON authority delta drifted: {key}"
            )

    task = _io_task(generation["task_io"], TASK_ID)
    if task["negative_tests"].count(NEGATIVE_ROW) != 1:
        raise ValidationFailure("V102 canonical JSON negative row drifted")
    for path in V1_002_JSON_PATHS:
        target = root / path
        if target.read_bytes() != _canonical_file_bytes(target):
            raise ValidationFailure(f"V102 V1-002 JSON drifted: {path}")
    next_task = next(
        row for row in generation["task_graph"]["tasks"] if row["id"] == "V1-002"
    )
    next_key = (
        next_task["execution_epoch"],
        next_task["unified_barrier"],
        next_task["lane_rank"],
        next_task["id"],
    )
    if next_key != (1, 11, 38, "V1-002"):
        raise ValidationFailure("V102 next-ready canonical key drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v104"
        or invalidation.get("generation") != "product-orchestration-v102"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor != _successor_invalidation(invalidated)
        or len(invalidated) != 252
        or invalidated[0] != NEXT_READY_PHASE
    ):
        raise ValidationFailure("V102 successor invalidation closure mismatch")
    for retained in (
        "V1-001#implementation",
        "V1-003#implementation",
        "V1-100#implementation",
        "V1-101#implementation",
    ):
        if retained in invalidated:
            raise ValidationFailure(f"V102 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    digest = hashlib.sha256((root / V101_POINTER).read_bytes()).hexdigest()
    if digest != V101_POINTER_SHA256:
        raise ValidationFailure("immutable Product V101 predecessor drift")
    if generation.get("generation") != "product-orchestration-v102":
        raise ValidationFailure("V102 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v102",
        "task_io": "tetra.v1.roadmap.task-io.v102",
        "capabilities": "tetra.v1.external-capabilities.v101",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v101",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v102",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v102",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v101"
        ),
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V102 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v102":
            raise ValidationFailure(f"V102 {key} generation mismatch")
    stale_probe = copy.deepcopy(generation)
    stale_probe["invalidation"]["authority_successor_invalidation"][
        "mismatched_output_locators"
    ] = []
    encoded = json.dumps(stale_probe, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V101 authority locator remains: " + ", ".join(stale)
        )
    _validate_canonical_json_contract(root, generation)
    _validate_invalidation(generation)
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    if generation != _build_generation(root):
        raise ValidationFailure("V102 generation differs from the exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"], "V1-002")
    return {
        "ready_phase_count": 1,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "proof_ref_mismatch_count": len(_BASE._proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _BASE._selector_identity_issues(generation)
        ),
        "v1_002_expanded_proof_case_count": proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V102 canonical JSON repair\n\n"
        "V102 preserves immutable V101. It serializes all 13 generated JSON "
        "authority members as strict RFC 8785 bytes and adds one exact V1-002 "
        "negative contract. The V1-002 implementation closure contains 252 "
        "phases. V1-002 remains the next repository-local implementation phase.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    for index, key in enumerate((
        "task_graph", "task_io", "capabilities", "evidence", "proof_modules",
        "proof_cases", "invalidation", "coverage", "local_output_catalog",
    )):
        values[OUTPUT_ORDER[index]] = _json_bytes(
            generation[key], canonical=True
        )
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v102",
        "generation": "product-orchestration-v102",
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
    }, canonical=True)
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
        "schema": "tetra.v1.roadmap.output-content-registry.v101",
        "generation": "product-orchestration-v102",
        "rows": output_rows,
        "row_count": len(output_rows),
    }, canonical=True)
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
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v100",
        "generation": "product-orchestration-v102",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    }, canonical=True)
    content_rows = [
        {
            "path": path,
            "bytes_u64": str(len(values[path])),
            "sha256": hashlib.sha256(values[path]).hexdigest(),
        }
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v102\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v102",
        "manifest_version": 102,
        "generation": "product-orchestration-v102",
        "active": True,
        "predecessor": {
            "path": V101_POINTER,
            "sha256": V101_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V102 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V102 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V102 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V102 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V102 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V101._matches_output(path, expected)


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
                "authoritative V102 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V102 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v102-stage-", dir=root))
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
                "published V102 member differs: " + ", ".join(stale)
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
        description="Product Orchestration V102 canonical JSON renderer"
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
        ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError
    ) as error:
        print(f"product-orchestration-v102: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
