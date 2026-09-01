#!/usr/bin/env python3
"""Publish V44 with exact product mutation selector identities."""

from __future__ import annotations

import argparse
import copy
from collections import Counter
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
    """The V44 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V43_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v43.py"
V43_POINTER = "docs/contracts/release/v1-authority-manifest.v43.json"
V43_POINTER_SHA256 = (
    "d79838799192be1635b885f51c6dba453dc24ca88d517dadd0de3ee117061c4f"
)
SOURCE_PHASE = "V1-000A#evidence"
NEXT_READY_PHASE = "V1-041T#implementation"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "roadmap_product_mutation_selector_identity_successor_v1.md"
)
EXPECTED_STALE_CASE_COUNT = 2946
EXPECTED_STALE_TASK_COUNT = 140
EXPECTED_STALE_SELECTOR_COUNT = 8
EXPECTED_EXPANDED_CASE_COUNT = 28558
EXECUTOR_PATHS = {
    "tools/cmd/v1-roadmap-exec",
    "tools/internal/v1roadmapexec/controller",
}
STALE_CORPUS_PATH = "tools/roadmapexec/mutation-corpus"


def _load_v43_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v43_for_v44", V43_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V43 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V43 = _load_v43_module()
_PHASE_PROJECTION = _V43._PHASE_PROJECTION
_DIGESTS = _V43._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v44.json",
    "docs/contracts/release/v1-roadmap-task-io.v44.json",
    "docs/contracts/release/v1-external-capabilities.v43.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v43.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v44.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v44.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v44.json",
    "docs/contracts/release/v1-roadmap-coverage.v44.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v43.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v44.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v43.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v42.json",
    (
        "docs/plans/2026-08-10-tetra-v1-product-orchestration-v44-"
        "selector-identity.md"
    ),
    "docs/contracts/release/v1-authority-manifest.v44.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SOURCE_PATHS = (
    V43_POINTER,
    "scripts/release/v1_0/product_orchestration_v43.py",
    "scripts/release/v1_0/validate-v1-roadmap-v43.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v43_v1_041p_r2_cap_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v44.py",
    "scripts/release/v1_0/validate-v1-roadmap-v44.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v44_selector_identity_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v44-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V43.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V43._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v43", "product-orchestration-v44"),
        ("tetra.v1.roadmap.task-graph.v43", "tetra.v1.roadmap.task-graph.v44"),
        ("tetra.v1.roadmap.task-io.v43", "tetra.v1.roadmap.task-io.v44"),
        ("tetra.v1.external-capabilities.v42", "tetra.v1.external-capabilities.v43"),
        (
            "tetra.v1.roadmap.evidence-contracts.v42",
            "tetra.v1.roadmap.evidence-contracts.v43",
        ),
        ("tetra.v1.roadmap.proof-registry.v43", "tetra.v1.roadmap.proof-registry.v44"),
        (
            "tetra.v1.roadmap.proof-case-manifest.v43",
            "tetra.v1.roadmap.proof-case-manifest.v44",
        ),
        ("tetra.v1.invalidation-graph.v45", "tetra.v1.invalidation-graph.v46"),
        ("tetra.v1.roadmap.coverage.v43", "tetra.v1.roadmap.coverage.v44"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v42",
            "tetra.v1.roadmap.local-output-contract-catalog.v43",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V44 invalidation source is absent")
    adjacency: dict[str, list[str]] = {}
    for edge in edges:
        adjacency.setdefault(edge["source"], []).append(edge["target"])
    seen = {source}
    stack = [source]
    while stack:
        node = stack.pop()
        for target in adjacency.get(node, []):
            if target not in seen:
                seen.add(target)
                stack.append(target)
    return [node for node in order if node in seen]


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}",
        "run-product-mutation-case",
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


def _proof_ref_mismatches(generation: dict[str, Any]) -> list[str]:
    return _V43._proof_ref_mismatches(generation)


def _recompute_proof_closure(generation: dict[str, Any]) -> None:
    _V43._recompute_proof_closure(generation)


def _selector_digest(selector_id: str) -> str:
    return hashlib.sha256(selector_id.encode("utf-8")).hexdigest()


def _selector_mismatch_stats(proof_cases: dict[str, Any]) -> dict[str, Any]:
    per_task: Counter[str] = Counter()
    selectors: set[str] = set()
    mismatch_count = 0
    for manifest in proof_cases["task_case_manifests"]:
        for case in manifest["cases"]:
            if case["selector_sha256"] != _selector_digest(case["selector_id"]):
                mismatch_count += 1
                per_task[manifest["task_id"]] += 1
                selectors.add(case["selector_id"])
    return {
        "case_count": mismatch_count,
        "task_count": len(per_task),
        "selector_count": len(selectors),
        "per_task_distribution": Counter(per_task.values()),
    }


def _refresh_selector_identities(proof_cases: dict[str, Any]) -> dict[str, Any]:
    before = _selector_mismatch_stats(proof_cases)
    all_case_ids: set[str] = set()
    changed = 0
    for manifest in proof_cases["task_case_manifests"]:
        task_id = manifest["task_id"]
        for case in manifest["cases"]:
            old_digest = case["selector_sha256"]
            expected = _selector_digest(case["selector_id"])
            if case["source_kind"] == "UNIVERSAL_FAMILY":
                suffix = "." + old_digest
                if not case["case_id"].endswith(suffix):
                    raise ValidationFailure(
                        f"{task_id} predecessor universal case-id suffix is invalid"
                    )
                case["case_id"] = case["case_id"][:-len(old_digest)] + expected
            elif old_digest != expected:
                raise ValidationFailure(
                    f"{task_id} non-universal selector identity unexpectedly drifted"
                )
            if old_digest != expected:
                changed += 1
            case["selector_sha256"] = expected
        manifest["cases"].sort(key=lambda row: row["case_id"].encode("utf-8"))
        case_ids = [row["case_id"] for row in manifest["cases"]]
        if len(case_ids) != len(set(case_ids)):
            raise ValidationFailure(f"{task_id} selector repair creates duplicate cases")
        if all_case_ids.intersection(case_ids):
            raise ValidationFailure("selector repair creates a cross-task duplicate case")
        all_case_ids.update(case_ids)
    after = _selector_mismatch_stats(proof_cases)
    return {"before": before, "after": after, "changed_case_count": changed}


def _selector_identity_issues(generation: dict[str, Any]) -> list[str]:
    issues: list[str] = []
    proof_rows = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    global_case_ids: set[str] = set()
    for manifest in generation["proof_cases"]["task_case_manifests"]:
        task_id = manifest["task_id"]
        proof = proof_rows.get(task_id)
        if proof is None:
            issues.append(f"{task_id}:missing-proof")
            continue
        families = {
            row["family_id"]: row
            for row in proof["universal_case_families"]
        }
        local_case_ids: set[str] = set()
        for case in manifest["cases"]:
            case_id = case["case_id"]
            expected = _selector_digest(case["selector_id"])
            if case["selector_sha256"] != expected:
                issues.append(f"{task_id}:{case_id}:selector-hash")
            if case["task_id"] != task_id or not case_id.startswith(task_id + "."):
                issues.append(f"{task_id}:{case_id}:task-prefix")
            if case["source_kind"] == "UNIVERSAL_FAMILY":
                if not case_id.endswith("." + expected):
                    issues.append(f"{task_id}:{case_id}:selector-case-id")
                family = families.get(case["source_id"])
                if family is None or case["selector_id"] not in family["selector_ids"]:
                    issues.append(f"{task_id}:{case_id}:orphan-family-selector")
            if case_id in local_case_ids or case_id in global_case_ids:
                issues.append(f"{task_id}:{case_id}:duplicate")
            local_case_ids.add(case_id)
            global_case_ids.add(case_id)
    return issues


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V43.load_generation(root)
    _V43.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v44"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v44",
        "generation": "product-orchestration-v44",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v44",
        "generation": "product-orchestration-v44",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v43"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v43"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v44"
    generation["proof_cases"]["schema"] = (
        "tetra.v1.roadmap.proof-case-manifest.v44"
    )
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v44",
        "generation": "product-orchestration-v44",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v43",
        "generation": "product-orchestration-v44",
    })

    repair = _refresh_selector_identities(generation["proof_cases"])
    expected_distribution = Counter({21: 138, 24: 2})
    if (
        repair["before"]["case_count"] != EXPECTED_STALE_CASE_COUNT
        or repair["before"]["task_count"] != EXPECTED_STALE_TASK_COUNT
        or repair["before"]["selector_count"] != EXPECTED_STALE_SELECTOR_COUNT
        or repair["before"]["per_task_distribution"] != expected_distribution
        or repair["after"]["case_count"] != 0
        or repair["changed_case_count"] != EXPECTED_STALE_CASE_COUNT
    ):
        raise ValidationFailure("V43 selector defect observation is not exact")
    _recompute_proof_closure(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v46",
        "generation": "product-orchestration-v44",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "PRODUCT_MUTATION_SELECTOR_IDENTITY_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "execution_kernel_owner_task_id": "WK-EXE-02",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "VERSIONED_PRODUCT_PROOF_SELECTOR_IDENTITY_STALE",
            "observed_failure_code": "PRODUCT_MUTATION_PROOF_CASE_IDENTITY_INVALID",
            "mismatched_task_count": EXPECTED_STALE_TASK_COUNT,
            "mismatched_case_count": EXPECTED_STALE_CASE_COUNT,
            "mismatched_selector_count": EXPECTED_STALE_SELECTOR_COUNT,
            "decision_successor_path": SUCCESSOR_PATH,
            "execution_kernel_bytes_reusable": True,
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
        raise ValidationFailure("V44 proof/case task closure mismatch")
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
            raise ValidationFailure(f"{task_id} V44 proof digest closure mismatch")
        total += len(manifest["cases"])
    if (
        total != EXPECTED_EXPANDED_CASE_COUNT
        or generation["proof_cases"]["expanded_case_count"] != total
    ):
        raise ValidationFailure("V44 expanded proof-case count changed")


def _validate_runner_ownership(generation: dict[str, Any]) -> None:
    wk02 = next(
        row for row in generation["task_io"]["bootstrap_tasks"]
        if row["task_id"] == "WK-EXE-02"
    )
    owned = {
        row["locator"] for row in wk02["paths"]
        if row.get("output_owner") == "WK-EXE-02"
    }
    if not EXECUTOR_PATHS.issubset(owned):
        raise ValidationFailure("WK-EXE-02 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        task_id = task["task_id"]
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task_id):
            raise ValidationFailure(f"{task_id} active mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if STALE_CORPUS_PATH in paths or not EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(f"{task_id} product runner owner path drifted")
        for locator in EXECUTOR_PATHS:
            row = paths[locator]
            if (
                row["access"] != "read"
                or row["producer"] != "WK-EXE-02"
                or row["baseline_producer"] != "WK-EXE-02"
                or row.get("output_owner") is not None
            ):
                raise ValidationFailure(
                    f"{task_id} product runner ownership binding is invalid"
                )


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V43_POINTER).read_bytes()).hexdigest() != V43_POINTER_SHA256:
        raise ValidationFailure("immutable Product V43 predecessor drift")
    if generation.get("generation") != "product-orchestration-v44":
        raise ValidationFailure("V44 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v44",
        "task_io": "tetra.v1.roadmap.task-io.v44",
        "capabilities": "tetra.v1.external-capabilities.v43",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v43",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v44",
        "proof_cases": "tetra.v1.roadmap.proof-case-manifest.v44",
        "coverage": "tetra.v1.roadmap.coverage.v44",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v43",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V44 {key} schema mismatch")

    selector_issues = _selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V44 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V44 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        proof_sha = proofs[evidence["task_id"]]["proof_contract_sha256"]
        if evidence["validator_dispatch"]["pass_predicate"]["proof_contract_sha256"] != proof_sha:
            raise ValidationFailure(
                f"{evidence['task_id']} V44 evidence dispatch proof hash mismatch"
            )

    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V43.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V43 authority locator remains: " + ", ".join(stale))
    _validate_runner_ownership(generation)

    predecessor_cases = _load(root, _V43.OUTPUT_ORDER[5])
    predecessor_stats = _selector_mismatch_stats(predecessor_cases)
    if (
        predecessor_stats["case_count"] != EXPECTED_STALE_CASE_COUNT
        or predecessor_stats["task_count"] != EXPECTED_STALE_TASK_COUNT
        or predecessor_stats["selector_count"] != EXPECTED_STALE_SELECTOR_COUNT
        or predecessor_stats["per_task_distribution"] != Counter({21: 138, 24: 2})
    ):
        raise ValidationFailure("immutable V43 selector defect observation drifted")

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or invalidation["schema"] != "tetra.v1.invalidation-graph.v46"
        or successor.get("successor_id")
        != "PRODUCT_MUTATION_SELECTOR_IDENTITY_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("execution_kernel_owner_task_id") != "WK-EXE-02"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "VERSIONED_PRODUCT_PROOF_SELECTOR_IDENTITY_STALE"
        or successor.get("observed_failure_code")
        != "PRODUCT_MUTATION_PROOF_CASE_IDENTITY_INVALID"
        or successor.get("mismatched_task_count") != EXPECTED_STALE_TASK_COUNT
        or successor.get("mismatched_case_count") != EXPECTED_STALE_CASE_COUNT
        or successor.get("mismatched_selector_count") != EXPECTED_STALE_SELECTOR_COUNT
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("execution_kernel_bytes_reusable") is not True
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V44 successor invalidation closure mismatch")
    if len(descendants) != 140 or any(
        not phase.endswith("#evidence") for phase in descendants
    ):
        raise ValidationFailure("V44 must invalidate all and only product evidence")
    if "V1-041P#implementation" in descendants:
        raise ValidationFailure("V44 invalidates the completed V1-041P implementation")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V43_POINTER).read_bytes()).hexdigest() != V43_POINTER_SHA256:
        raise ValidationFailure("immutable Product V43 predecessor drift")
    predecessor = _V43.load_generation(root)
    _V43.validate_generation(root, predecessor)
    stats = _selector_mismatch_stats(predecessor["proof_cases"])
    if stats["case_count"] != EXPECTED_STALE_CASE_COUNT:
        raise ValidationFailure("V43 no longer reproduces the selector identity defect")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": [NEXT_READY_PHASE],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
            "CAP-SURFACE-INPUT-SNAPSHOT-V1",
        ],
        "proof_ref_mismatch_count": len(_proof_ref_mismatches(generation)),
        "selector_identity_mismatch_count": len(
            _selector_identity_issues(generation)
        ),
        "repaired_selector_case_count": EXPECTED_STALE_CASE_COUNT,
        "invalidated_product_evidence_phase_count": 140,
        "authority_repair_owner_task_id": "V1-100",
        "execution_kernel_owner_task_id": "WK-EXE-02",
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V44 selector-identity successor\n\n"
        "V44 preserves immutable V43, bootstrap trust, the exact WK-EXE-02 "
        "runner bytes, and every completed product implementation through "
        "V1-041P. V43 contains 2,946 universal mutation cases across all 140 "
        "product tasks whose versioned selector strings no longer match their "
        "stored hashes or case-id suffixes. V44 recomputes both identities from "
        "the exact current selector bytes, recomputes every dependent proof and "
        "authority digest, and invalidates the exact 140 product evidence phases "
        "from V1-000A#evidence. V1-100 owns the authority successor; WK-EXE-02 "
        "retains the unchanged execution ABI; WK-EXE-05 remains outside the "
        "product runner boundary. No case deletion, compatibility fallback, "
        "stale restamp, evidence reuse, or simulated capability is admitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v44",
        "generation": "product-orchestration-v44",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v43",
        "generation": "product-orchestration-v44",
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
        "schema": "tetra.v1.roadmap.generation-closure.v42",
        "generation": "product-orchestration-v44",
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
        b"tetra-product-orchestration-v44\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "execution_kernel_owner_task_id": "WK-EXE-02",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable": True,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v45",
        "manifest_version": 44,
        "generation": "product-orchestration-v44",
        "active": True,
        "predecessor": {
            "path": V43_POINTER,
            "sha256": V43_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V44 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V44 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V44 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V44 active manifest is not canonical JSON")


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
                "authoritative V44 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V44 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v44-stage-", dir=root))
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
            raise ValidationFailure("published V44 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V44 selector-identity successor renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v44: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
