#!/usr/bin/env python3
"""Publish V59 with the exact TD-004-I contract for V1-024."""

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
    """The V59 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V58_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v58.py"
V58_POINTER = "docs/contracts/release/v1-authority-manifest.v58.json"
V58_POINTER_SHA256 = (
    "2d23ab080e8579a9aaaa14c301273f72922b19dfdb7fb990620d826d766f87b5"
)
TASK_ID = "V1-024"
SOURCE_PHASE = "V1-024#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
ISLAND_CONTRACT_PATH = "docs/architecture/island_runtime_v1.md"
ISLAND_LAYOUT_SHA256 = (
    "aaa5757729f33dcdf1d33a88e735364d91da88e4239d9e0564fd629b393cf993"
)
EXPECTED_EXPANDED_CASE_COUNT = 28615
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v59"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v59"
SUCCESSOR_PATH = "docs/architecture/island_runtime_authority_successor_v1.md"


def _load_v58_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v58_for_v59", V58_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V58 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V58 = _load_v58_module()
_BASE = _V58._BASE
_PHASE_PROJECTION = _V58._PHASE_PROJECTION
_DIGESTS = _V58._DIGESTS

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v59.json",
    "docs/contracts/release/v1-roadmap-task-io.v59.json",
    "docs/contracts/release/v1-external-capabilities.v58.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v58.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v59.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v59.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v61.json",
    "docs/contracts/release/v1-roadmap-coverage.v59.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v58.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v59.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v58.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v57.json",
    (
        "docs/plans/2026-08-12-tetra-v1-product-orchestration-v59-"
        "v1-024-island-contract.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v59.json",
    "docs/contracts/release/v1-authority-manifest.v59.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V58_POINTER,
    "scripts/release/v1_0/product_orchestration_v58.py",
    "scripts/release/v1_0/validate-v1-roadmap-v58.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v58_v1_023i_evidence_readiness_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v59.py",
    "scripts/release/v1_0/validate-v1-roadmap-v59.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v59_v1_024_island_contract_successor_test.py"
    ),
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v59-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V58.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V58._json_bytes(value, canonical=canonical)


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
        ("product-orchestration-v58", "product-orchestration-v59"),
        ("tetra.v1.roadmap.task-graph.v58", "tetra.v1.roadmap.task-graph.v59"),
        ("tetra.v1.roadmap.task-io.v58", "tetra.v1.roadmap.task-io.v59"),
        ("tetra.v1.external-capabilities.v57", "tetra.v1.external-capabilities.v58"),
        (
            "tetra.v1.roadmap.evidence-contracts.v57",
            "tetra.v1.roadmap.evidence-contracts.v58",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v58",
            "tetra.v1.roadmap.proof-registry.v59",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v58",
            "tetra.v1.roadmap.proof-case-manifest.v59",
        ),
        ("tetra.v1.roadmap.proof-cases.v58", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v60", "tetra.v1.invalidation-graph.v61"),
        ("tetra.v1.roadmap.coverage.v58", "tetra.v1.roadmap.coverage.v59"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v57",
            "tetra.v1.roadmap.local-output-contract-catalog.v58",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v57",
            "tetra.v1.roadmap.output-content-registry.v58",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v56",
            "tetra.v1.roadmap.generation-closure.v57",
        ),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    if source not in {row["node_id"] for row in nodes}:
        raise ValidationFailure("V59 invalidation source is absent")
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
        "consumption_phase": "implementation",
    }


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
        "generation": "product-orchestration-v59",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _repair_island_contract(generation: dict[str, Any]) -> None:
    task = _graph_task(generation["task_graph"])
    detail = task["authored_task_detail"]
    old = detail["implement"][2]
    if "IslandOwnerSlotV1" not in old or "live-borrow count" not in old:
        raise ValidationFailure("V58 IslandOwnerSlotV1 contradiction is absent")
    detail["implement"][2] = (
        "Implement MC-30..37 against TD-003-O registry schema "
        "c846939b1700003f0730eeb9baf1a4db15ebaefa5050eaba4da3519523a26997 "
        "and the TD-004-I Island layout " + ISLAND_LAYOUT_SHA256 + ". Define "
        "65,536 fixed IslandOwnerSlotV2 rows: an 8,388,608-byte row extent, "
        "128-byte rows aligned to 64, a stable ordinal/u48 capability epoch, "
        "nonwrapping lifecycle generation, exact capacity, Memory domain and "
        "authority pair, backing identity, bump high-water, operation_gate, "
        "flags, free-list identity, retention sequence, mapped length and last "
        "scrubbed epoch. The compiler proves lexical borrow closure; no runtime "
        "live_borrows counter exists. island_new reserves OPENING, opens the "
        "architecture-fixed process-child ISLAND domain, completes the sealed "
        "two-symbol backing transaction and release-publishes ACTIVE only after "
        "the complete row is valid. Reset consumes the old capability, closes "
        "operation admission, scrubs the exact used high-water and publishes a "
        "fresh epoch. Drop closes admission, authenticates the pair, completes "
        "normal unmap or bounded debug retention and only then returns, retains "
        "or retires the row. Implement the bounded provider domain_move protocol: "
        "at most 256 unique 32-byte entries, checked requested and usable sums, "
        "all source/destination validation, unique-domain pins and ascending "
        "nonblocking locks before a no-fail ownership commit. Whole-Island "
        "transfer moves the affine owner handle; its domain remains a direct "
        "process child. Replace public free(island) prose and examples with "
        "drop; legacy spelling is a migration diagnostic, never an alias."
    )
    if "TD-004-I" in task["decisions"]:
        raise ValidationFailure("V58 already binds TD-004-I")
    task["decisions"].insert(task["decisions"].index("TD-004") + 1, "TD-004-I")
    authored_path = "E:" + ISLAND_CONTRACT_PATH
    if authored_path in detail["files"]:
        raise ValidationFailure("V58 already declares the Island contract input")
    detail["files"].insert(1, authored_path)
    detail["forbidden"] += (
        " Do not add a runtime live-borrow counter, raw-pointer Island identity, "
        "pointer-token adapter, rolling debug quarantine or Island symbols to "
        "the Memory full provider or Kernel companion."
    )
    detail["done"] = detail["done"].replace(
        "active borrow at close", "live compiler-tracked borrow at reset/drop/transfer"
    )

    io = _io_task(generation["task_io"])
    if any(row["locator"] == ISLAND_CONTRACT_PATH for row in io["paths"]):
        raise ValidationFailure("V58 already owns the Island contract path")
    io["paths"].append(_authority_read_path(ISLAND_CONTRACT_PATH))
    io["paths"].sort(key=lambda row: row["locator"].encode())
    io["negative_tests"] = [detail["forbidden"]]

    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    read_inputs = sorted(
        [row["locator"] for row in io["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    for claim in proof["done_claims"]:
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
        if claim["claim_kind"] == "TASK_AGGREGATE":
            claim["summary"] = detail["done"]
            claim["provenance_text_sha256"] = hashlib.sha256(
                detail["done"].encode("utf-8")
            ).hexdigest()
    rule = proof["forbidden_rules"][0]
    rule["summary"] = detail["forbidden"]
    rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U02-INPUT"
    )
    manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == TASK_ID
    )
    _V58._V57._V56._V55._V54._regenerate_family_cases(
        TASK_ID, family, manifest, read_inputs
    )

    io["evidence_requirements"][-1] = detail["done"]
    evidence = next(
        row for row in generation["evidence"]["contracts"]
        if row["task_id"] == TASK_ID
    )
    evidence["negative_tests"] = [detail["forbidden"]]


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
        raise ValidationFailure("V59 proof/case task closure mismatch")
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
            raise ValidationFailure(f"{task_id} V59 proof digest closure mismatch")
        total += len(manifest["cases"])
    if total != EXPECTED_EXPANDED_CASE_COUNT:
        raise ValidationFailure(
            f"V59 expanded proof-case count is {total}, "
            f"want {EXPECTED_EXPANDED_CASE_COUNT}"
        )
    if generation["proof_cases"]["expanded_case_count"] != total:
        raise ValidationFailure("V59 proof-case aggregate count drifted")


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


def _validate_scoped_registry(generation: dict[str, Any]) -> None:
    if generation["proof_cases"].get("schema") != GLOBAL_SCHEMA:
        raise ValidationFailure("V59 complete mutation registry identity drifted")
    scoped = generation["scoped_proof_cases"]
    expected = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v59"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
        or len(_json_bytes(scoped)) >= _V58.DEFAULT_CANONICAL_LIMIT
        or len(_json_bytes(generation["proof_cases"]))
        <= _V58.DEFAULT_CANONICAL_LIMIT
    ):
        raise ValidationFailure("V59 scoped V1-023I registry drifted")
    task = next(
        row for row in generation["task_io"]["tasks"]
        if row["task_id"] == "V1-023I"
    )
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (SCOPED_PROOF_CASES_PATH, GLOBAL_PROOF_CASES_PATH):
        row = paths.get(locator)
        if (
            row is None
            or row["access"] != "read"
            or row["producer"] != "authority-baseline"
            or row.get("output_owner") is not None
        ):
            raise ValidationFailure(f"V59 proof input binding drifted: {locator}")
    domain = next(
        row for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    domain_index = domain["argv"].index("--proof-cases") + 1
    if domain["argv"][domain_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V59 V1-023I domain command lost scoped registry")


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V58.load_generation(root)
    _V58.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v59"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v59",
        "generation": "product-orchestration-v59",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v59",
        "generation": "product-orchestration-v59",
    })
    generation["capabilities"].update({
        "schema": "tetra.v1.external-capabilities.v58",
        "generation": "product-orchestration-v59",
    })
    generation["evidence"].update({
        "schema": "tetra.v1.roadmap.evidence-contracts.v58",
        "generation": "product-orchestration-v59",
    })
    generation["proof_modules"].update({
        "schema": "tetra.v1.roadmap.proof-registry.v59",
        "generation": "product-orchestration-v59",
    })
    generation["proof_cases"].update({
        "schema": GLOBAL_SCHEMA,
        "generation": "product-orchestration-v59",
    })
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v59",
        "generation": "product-orchestration-v59",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v58",
        "generation": "product-orchestration-v59",
    })
    _repair_island_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V59 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v61",
        "generation": "product-orchestration-v59",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "V1_024_ISLAND_CONTRACT_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_024_ISLAND_OWNER_CONTRACT_SUPERSEDED",
            "observed_failure_code": "TASK_ARCHITECTURE_CONTRACT_MISMATCH",
            "mismatched_task_id": TASK_ID,
            "decision_successor_path": SUCCESSOR_PATH,
            "superseded_contract": "IslandOwnerSlotV1",
            "active_contract": "IslandOwnerSlotV2",
            "active_decision_id": "TD-004-I",
            "active_layout_sha256": ISLAND_LAYOUT_SHA256,
            "added_input_locators": [ISLAND_CONTRACT_PATH],
            "repaired_authority_locators": [OUTPUT_ORDER[0], OUTPUT_ORDER[1]],
            "repaired_contract_fields": [
                "island_owner_layout",
                "island_capability_identity",
                "island_operation_gate",
                "island_backing_lifecycle",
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


def _validate_island_contract(generation: dict[str, Any]) -> None:
    task = _graph_task(generation["task_graph"])
    detail = task["authored_task_detail"]
    implementation = detail["implement"][2]
    required = (
        "IslandOwnerSlotV2",
        "8,388,608-byte",
        "128-byte rows",
        "operation_gate",
        ISLAND_LAYOUT_SHA256,
    )
    if (
        "TD-004-I" not in task["decisions"]
        or any(token not in implementation for token in required)
        or "IslandOwnerSlotV1" in implementation
        or "live-borrow count" in implementation
        or "E:" + ISLAND_CONTRACT_PATH not in detail["files"]
        or "runtime live-borrow counter" not in detail["forbidden"]
    ):
        raise ValidationFailure("V59 TD-004-I authored contract drifted")
    io = _io_task(generation["task_io"])
    paths = {row["locator"]: row for row in io["paths"]}
    row = paths.get(ISLAND_CONTRACT_PATH)
    if row != _authority_read_path(ISLAND_CONTRACT_PATH):
        raise ValidationFailure("V59 Island architecture input binding drifted")
    read_inputs = sorted(
        [row["locator"] for row in io["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
    if any(
        claim.get("input_locator_ids") != read_inputs
        for claim in proof["done_claims"]
    ):
        raise ValidationFailure("V59 Island proof input closure drifted")
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U02-INPUT"
    )
    if family["selector_ids"] != read_inputs:
        raise ValidationFailure("V59 Island mutation input closure drifted")
    if io["negative_tests"] != [detail["forbidden"]]:
        raise ValidationFailure("V59 Island negative contract drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V58_POINTER).read_bytes()).hexdigest() != V58_POINTER_SHA256:
        raise ValidationFailure("immutable Product V58 predecessor drift")
    if generation.get("generation") != "product-orchestration-v59":
        raise ValidationFailure("V59 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v59",
        "task_io": "tetra.v1.roadmap.task-io.v59",
        "capabilities": "tetra.v1.external-capabilities.v58",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v58",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v59",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v59",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v58"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V59 {key} schema mismatch")
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V59 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    _validate_proof_digests(generation)
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V59 proof-reference closure mismatch: "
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
                f"{evidence['task_id']} V59 evidence dispatch proof hash mismatch"
            )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V58 authority locator remains: " + ", ".join(stale)
        )
    _validate_runner_ownership(generation)
    _V58._V57._V56._V55._V54._validate_v1_023a_contract(generation)
    _V58._V57._V56._V55._validate_v1_023i_gate(generation)
    _validate_scoped_registry(generation)
    _validate_island_contract(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v61"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id") != "V1_024_ISLAND_CONTRACT_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason") != "V1_024_ISLAND_OWNER_CONTRACT_SUPERSEDED"
        or successor.get("observed_failure_code")
        != "TASK_ARCHITECTURE_CONTRACT_MISMATCH"
        or successor.get("mismatched_task_id") != TASK_ID
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("superseded_contract") != "IslandOwnerSlotV1"
        or successor.get("active_contract") != "IslandOwnerSlotV2"
        or successor.get("active_decision_id") != "TD-004-I"
        or successor.get("active_layout_sha256") != ISLAND_LAYOUT_SHA256
        or successor.get("added_input_locators") != [ISLAND_CONTRACT_PATH]
        or successor.get("repaired_authority_locators")
        != [OUTPUT_ORDER[0], OUTPUT_ORDER[1]]
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable") is not True
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V59 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation", "V1-023B#implementation",
        "V1-023A#implementation", "V1-022#implementation",
        "V1-041#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V59 invalidated retained phase {retained}")


def validate_predecessor(root: Path) -> None:
    if hashlib.sha256((root / V58_POINTER).read_bytes()).hexdigest() != V58_POINTER_SHA256:
        raise ValidationFailure("immutable Product V58 predecessor drift")
    _V58.validate_generation(root, _V58.load_generation(root))


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    task_proof = next(
        row for row in generation["proof_modules"]["proof_contracts"]
        if row["task_id"] == TASK_ID
    )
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
        "v1_024_expanded_proof_case_count": task_proof["expanded_case_count"],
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
        "# Tetra v1 Product Orchestration V59 V1-024 Island contract\n\n"
        "V59 preserves immutable V58 and every completed implementation. The "
        "V58 V1-024 row still names the superseded 64-byte IslandOwnerSlotV1 "
        "and a runtime live-borrow counter. V59 binds the task to TD-004-I, "
        "the 128-byte IslandOwnerSlotV2 and exact layout digest "
        f"`{ISLAND_LAYOUT_SHA256}`. It adds the canonical Island architecture "
        "as a read input, refreshes all dependent proof authority and "
        "invalidates exactly from `V1-024#implementation`. It adds no "
        "compatibility row, fabricated evidence or publication.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v59",
        "generation": "product-orchestration-v59",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v58",
        "generation": "product-orchestration-v59",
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
        "schema": "tetra.v1.roadmap.generation-closure.v57",
        "generation": "product-orchestration-v59",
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
        b"tetra-product-orchestration-v59\0"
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
        "schema": "tetra.v1.authority-manifest.v59",
        "manifest_version": 59,
        "generation": "product-orchestration-v59",
        "active": True,
        "predecessor": {
            "path": V58_POINTER,
            "sha256": V58_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V59 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V59 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V59 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V59 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V58._matches_output(path, expected)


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
                "authoritative V59 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V59 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v59-stage-", dir=root))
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
            raise ValidationFailure("published V59 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V59 V1-024 Island-contract renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v59: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
