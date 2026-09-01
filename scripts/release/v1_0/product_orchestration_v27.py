#!/usr/bin/env python3
"""Publish V27 with the product mutation ABI under the WK-EXE-02 owner."""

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
    """The V27 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V26_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v26.py"
V26_POINTER = "docs/contracts/release/v1-authority-manifest.v26.json"
V26_POINTER_SHA256 = (
    "059099fe2acbc6b1b66aa45e94875ba088628c88cb436c3f51a271b1ef4ceb9c"
)
STALE_CORPUS_PATH = "tools/roadmapexec/mutation-corpus"
EXECUTOR_PATHS = (
    "tools/cmd/v1-roadmap-exec",
    "tools/internal/v1roadmapexec/controller",
)
CAPABILITY_AUTHORITY_PATH = (
    "docs/contracts/release/v1-external-capabilities.v26.json"
)


def _load_v26_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v26", V26_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V26 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V26 = _load_v26_module()
_PHASE_PROJECTION = _V26._PHASE_PROJECTION
_DIGESTS = _V26._V25._V24._V23._V22._V21._V20._V19

OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v27.json",
    "docs/contracts/release/v1-roadmap-task-io.v27.json",
    "docs/contracts/release/v1-external-capabilities.v26.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v26.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v27.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v27.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v27.json",
    "docs/contracts/release/v1-roadmap-coverage.v27.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v26.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v26.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v26.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v25.json",
    "docs/plans/2026-08-09-tetra-v1-product-orchestration-v27-execution-owner.md",
    "docs/contracts/release/v1-authority-manifest.v27.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
AUTHORITY_MANIFEST_PATH = ACTIVE_POINTER
SOURCE_PATHS = (
    V26_POINTER,
    "scripts/release/v1_0/product_orchestration_v26.py",
    "scripts/release/v1_0/validate-v1-roadmap-v26.py",
    "scripts/release/v1_0/product_orchestration_v27.py",
    "scripts/release/v1_0/validate-v1-roadmap-v27.py",
    "tools/scriptstest/release_v10/product_orchestration_v27_execution_owner_test.py",
    "docs/architecture/roadmap_product_mutation_runner_v1.md",
    "tools/cmd/v1-roadmap-exec/main.go",
    "tools/cmd/v1-roadmap-exec/main_test.go",
    "tools/internal/v1roadmapexec/controller/product_mutation.go",
    "tools/internal/v1roadmapexec/controller/product_mutation_test.go",
)
JOURNAL = ".product-orchestration-v27-transaction.json"
_PATH_REPLACEMENTS = dict(zip(_V26.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V26._json_bytes(value, canonical=canonical)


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
    replacements = (
        ("product-orchestration-v26", "product-orchestration-v27"),
        ("tetra.v1.roadmap.task-graph.v26", "tetra.v1.roadmap.task-graph.v27"),
        ("tetra.v1.roadmap.task-io.v26", "tetra.v1.roadmap.task-io.v27"),
        ("tetra.v1.external-capabilities.v25", "tetra.v1.external-capabilities.v26"),
        ("tetra.v1.roadmap.evidence-contracts.v25", "tetra.v1.roadmap.evidence-contracts.v26"),
        ("tetra.v1.roadmap.proof-registry.v26", "tetra.v1.roadmap.proof-registry.v27"),
        ("tetra.v1.roadmap.proof-case-manifest.v26", "tetra.v1.roadmap.proof-case-manifest.v27"),
        ("tetra.v1.roadmap.coverage.v26", "tetra.v1.roadmap.coverage.v27"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v25", "tetra.v1.roadmap.local-output-contract-catalog.v26"),
    )
    for old, new in replacements:
        value = value.replace(old, new)
    return value


def _contract(container: dict[str, Any], key: str, task_id: str) -> dict[str, Any]:
    return next(row for row in container[key] if row["task_id"] == task_id)


def _executor_path(locator: str) -> dict[str, Any]:
    return {
        "locator": locator,
        "kind": "directory",
        "role": "generated",
        "scope": "recursive",
        "access": "read",
        "producer": "WK-EXE-02",
        "baseline_producer": "WK-EXE-02",
        "output_owner": None,
        "producer_closure": ["WK-EXE-02"],
        "baseline_state": "producer_owned",
        "digest_rule": "canonical-tree-sha256",
        "availability_phase": "implementation",
        "consumption_phase": "evidence",
    }


def _capability_authority_path() -> dict[str, Any]:
    return {
        "locator": CAPABILITY_AUTHORITY_PATH,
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
        "consumption_phase": "evidence",
    }


def _mutation_argv(task_id: str) -> list[str]:
    return [
        "${TETRA_ROADMAP_EXEC}",
        "run-product-mutation-case",
        "--authority-manifest", AUTHORITY_MANIFEST_PATH,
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


def _regenerate_u02_cases(
    task_id: str,
    proof: dict[str, Any],
    manifest: dict[str, Any],
    selectors: list[str],
) -> None:
    family = next(
        row for row in proof["universal_case_families"]
        if row["family_id"] == "U02-INPUT"
    )
    old = [row for row in manifest["cases"] if row["source_id"] == "U02-INPUT"]
    templates: dict[str, dict[str, Any]] = {}
    for row in old:
        templates.setdefault(row["mutation_operator_id"], row)
    operator_ids = {
        row["mutation_operator_id"] for row in family["operator_bindings"]
    }
    if set(templates) != operator_ids:
        raise ValidationFailure(f"{task_id} U02 operator templates are incomplete")
    family["selector_ids"] = selectors
    family["expected_expanded_case_count"] = (
        len(selectors) * len(family["operator_bindings"])
    )
    retained = [row for row in manifest["cases"] if row["source_id"] != "U02-INPUT"]
    expanded: list[dict[str, Any]] = []
    index = 0
    for selector in selectors:
        selector_sha = hashlib.sha256(selector.encode("utf-8")).hexdigest()
        for binding in family["operator_bindings"]:
            index += 1
            row = copy.deepcopy(templates[binding["mutation_operator_id"]])
            row.update({
                "case_id": f"{task_id}.U02-INPUT.{index:06d}.{selector_sha}",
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
                "runner_binding_id": f"IN-TASK:{task_id}",
            })
            expanded.append(row)
    manifest["cases"] = sorted(
        [*retained, *expanded], key=lambda row: row["case_id"].encode("utf-8")
    )


def _repair_execution_owner(generation: dict[str, Any]) -> None:
    proofs = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    manifests = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    for task in generation["task_io"]["tasks"]:
        task_id = task["task_id"]
        commands = [
            row for row in task["commands"] if row["class"] == "mutation_runner"
        ]
        if len(commands) != 1:
            raise ValidationFailure(f"{task_id} mutation runner is absent or duplicated")
        command = commands[0]
        if (
            command["id"] != task_id + ".mutation_runner.0"
            or command["argv"][:4] != [
                "go", "run", "-buildvcs=false",
                "./tools/roadmapexec/mutation-corpus",
            ]
        ):
            raise ValidationFailure(f"{task_id} V26 mutation owner shape is unexpected")
        command["argv"] = _mutation_argv(task_id)
        command["execution_phase"] = "evidence"
        command["environment_refs"] = [
            "TETRA_CAPABILITY_RECEIPT_ROOT",
            "TETRA_FAILURE_CASE_ID",
            "TETRA_MUTATION_RESULT",
            "TETRA_PRIVATE_STAGE",
            "TETRA_ROADMAP_EXEC",
        ]
        task["paths"] = [
            row for row in task["paths"]
            if row["locator"] not in {
                STALE_CORPUS_PATH,
                CAPABILITY_AUTHORITY_PATH,
                AUTHORITY_MANIFEST_PATH,
                *EXECUTOR_PATHS,
            }
        ]
        task["paths"].extend(_executor_path(path) for path in EXECUTOR_PATHS)
        task["paths"].append(_capability_authority_path())
        manifest_path = _capability_authority_path()
        manifest_path["locator"] = AUTHORITY_MANIFEST_PATH
        task["paths"].append(manifest_path)
        task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))

        proof = proofs[task_id]
        for claim in proof["done_claims"]:
            inputs = [
                path for path in claim["input_locator_ids"]
                if path not in {
                    STALE_CORPUS_PATH,
                    CAPABILITY_AUTHORITY_PATH,
                    AUTHORITY_MANIFEST_PATH,
                    *EXECUTOR_PATHS,
                }
            ]
            claim["input_locator_ids"] = sorted(
                [
                    *inputs,
                    AUTHORITY_MANIFEST_PATH,
                    CAPABILITY_AUTHORITY_PATH,
                    *EXECUTOR_PATHS,
                ],
                key=lambda value: value.encode("utf-8"),
            )
        family = next(
            row for row in proof["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )
        selectors = [
            path for path in family["selector_ids"]
            if path not in {
                STALE_CORPUS_PATH,
                CAPABILITY_AUTHORITY_PATH,
                AUTHORITY_MANIFEST_PATH,
                *EXECUTOR_PATHS,
            }
        ]
        selectors = sorted(
            [
                *selectors,
                AUTHORITY_MANIFEST_PATH,
                CAPABILITY_AUTHORITY_PATH,
                *EXECUTOR_PATHS,
            ],
            key=lambda value: value.encode("utf-8"),
        )
        _regenerate_u02_cases(task_id, proof, manifests[task_id], selectors)


def _repair_domain_fixture_baselines(generation: dict[str, Any]) -> None:
    graph_rows = {
        row.get("id", row.get("task_id")): row
        for row in [
            *generation["task_graph"]["bootstrap_tasks"],
            *generation["task_graph"]["tasks"],
        ]
    }
    for proof in generation["proof_modules"]["proof_contracts"]:
        task_id = proof["task_id"]
        baseline = hashlib.sha256(
            _json_bytes(graph_rows[task_id], canonical=True)
        ).hexdigest()
        for case in proof["domain_failure_cases"]:
            fixture = case["fixture_binding"]
            if fixture["kind"] == "STATIC_GRAPH_FIXTURE":
                fixture["baseline_sha256"] = baseline


def _descendants(nodes: list[dict[str, Any]], edges: list[dict[str, Any]], order: list[str], source: str) -> list[str]:
    node_ids = {row["node_id"] for row in nodes}
    if source not in node_ids:
        raise ValidationFailure("V27 invalidation source is absent")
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


def _close_dispatch_proof_hashes(generation: dict[str, Any]) -> None:
    proofs = {
        row["task_id"]: row["proof_contract_sha256"]
        for row in generation["proof_modules"]["proof_contracts"]
    }
    for evidence in generation["evidence"]["contracts"]:
        proof_sha = proofs[evidence["task_id"]]
        if evidence["proof_contract_ref"]["proof_contract_sha256"] != proof_sha:
            raise ValidationFailure(f"{evidence['task_id']} proof reference did not close")
        evidence["validator_dispatch"]["pass_predicate"]["proof_contract_sha256"] = proof_sha


def _build_generation(root: Path) -> dict[str, Any]:
    generation = _replace(copy.deepcopy(_V26.load_generation(root)))
    generation["generation"] = "product-orchestration-v27"
    generation["task_graph"].update({
        "schema": "tetra.v1.roadmap.task-graph.v27",
        "generation": "product-orchestration-v27",
    })
    generation["task_io"].update({
        "schema": "tetra.v1.roadmap.task-io.v27",
        "generation": "product-orchestration-v27",
    })
    generation["capabilities"]["schema"] = "tetra.v1.external-capabilities.v26"
    generation["evidence"]["schema"] = "tetra.v1.roadmap.evidence-contracts.v26"
    generation["proof_modules"]["schema"] = "tetra.v1.roadmap.proof-registry.v27"
    generation["proof_cases"]["schema"] = "tetra.v1.roadmap.proof-case-manifest.v27"
    generation["coverage"].update({
        "schema": "tetra.v1.roadmap.coverage.v27",
        "generation": "product-orchestration-v27",
    })
    generation["local_output_catalog"].update({
        "schema": "tetra.v1.roadmap.local-output-contract-catalog.v26",
        "generation": "product-orchestration-v27",
    })
    _repair_execution_owner(generation)
    _repair_domain_fixture_baselines(generation)
    _V26._V25._V24._V23._V22._V21._recompute_proof_closure(generation)
    _close_dispatch_proof_hashes(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    source = "WK-EXE-02#implementation"
    invalidated = _descendants(nodes, edges, order, source)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v29",
        "generation": "product-orchestration-v27",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "PRODUCT_MUTATION_RUNNER_OWNER_V1",
            "owner_task_id": "WK-EXE-02",
            "source_phase_id": source,
            "next_ready_phase_id": source,
            "reason": "EXECUTION_KERNEL_PRODUCT_MUTATION_ABI_ADDED",
            "prior_bootstrap_trust_reusable": False,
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


def _proof_ref_mismatches(generation: dict[str, Any]) -> list[str]:
    return _V26._proof_ref_mismatches(generation)


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V26_POINTER).read_bytes()).hexdigest() != V26_POINTER_SHA256:
        raise ValidationFailure("immutable Product V26 predecessor drift")
    _V26.validate_generation(root, _V26.load_generation(root))
    if generation.get("generation") != "product-orchestration-v27":
        raise ValidationFailure("V27 generation identity mismatch")
    if generation["task_graph"].get("schema") != "tetra.v1.roadmap.task-graph.v27":
        raise ValidationFailure("V27 task graph schema mismatch")
    if generation["task_io"].get("schema") != "tetra.v1.roadmap.task-io.v27":
        raise ValidationFailure("V27 task I/O schema mismatch")
    mismatches = _proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V27 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [path for path in _V26.OUTPUT_ORDER[:-1] if path in encoded]
    if stale:
        raise ValidationFailure("stale V26 authority locator remains: " + ", ".join(stale))

    proof_rows = {
        row["task_id"]: row
        for row in generation["proof_modules"]["proof_contracts"]
    }
    case_rows = {
        row["task_id"]: row
        for row in generation["proof_cases"]["task_case_manifests"]
    }
    if set(case_rows) != set(proof_rows):
        raise ValidationFailure("V27 proof-case task closure changed")
    for task in generation["task_io"]["tasks"]:
        task_id = task["task_id"]
        commands = [row for row in task["commands"] if row["class"] == "mutation_runner"]
        if len(commands) != 1:
            raise ValidationFailure(f"{task_id} mutation runner is absent or duplicated")
        command = commands[0]
        if (
            command["id"] != task_id + ".mutation_runner.0"
            or command["argv"] != _mutation_argv(task_id)
            or command["execution_phase"] != "evidence"
            or command["environment_refs"] != [
                "TETRA_CAPABILITY_RECEIPT_ROOT",
                "TETRA_FAILURE_CASE_ID",
                "TETRA_MUTATION_RESULT",
                "TETRA_PRIVATE_STAGE",
                "TETRA_ROADMAP_EXEC",
            ]
        ):
            raise ValidationFailure(f"{task_id} product mutation ABI is invalid")
        paths = {row["locator"]: row for row in task["paths"]}
        manifest_path = _capability_authority_path()
        manifest_path["locator"] = AUTHORITY_MANIFEST_PATH
        if (
            STALE_CORPUS_PATH in paths
            or not set(EXECUTOR_PATHS).issubset(paths)
            or paths.get(CAPABILITY_AUTHORITY_PATH)
            != _capability_authority_path()
            or paths.get(AUTHORITY_MANIFEST_PATH) != manifest_path
        ):
            raise ValidationFailure(f"{task_id} product mutation owner paths are invalid")
        for locator in EXECUTOR_PATHS:
            if paths[locator] != _executor_path(locator):
                raise ValidationFailure(f"{task_id} executor path binding is invalid: {locator}")
        proof = proof_rows[task_id]
        family = next(
            row for row in proof["universal_case_families"]
            if row["family_id"] == "U02-INPUT"
        )
        required_inputs = {
            *EXECUTOR_PATHS,
            AUTHORITY_MANIFEST_PATH,
            CAPABILITY_AUTHORITY_PATH,
        }
        if (
            STALE_CORPUS_PATH in family["selector_ids"]
            or not required_inputs.issubset(family["selector_ids"])
        ):
            raise ValidationFailure(f"{task_id} U02 executor selector closure is invalid")
        for claim in proof["done_claims"]:
            if (
                STALE_CORPUS_PATH in claim["input_locator_ids"]
                or not required_inputs.issubset(claim["input_locator_ids"])
            ):
                raise ValidationFailure(f"{task_id} claim executor input closure is invalid")

    evidence_rows = {
        row["task_id"]: row for row in generation["evidence"]["contracts"]
    }
    if set(evidence_rows) != {row["task_id"] for row in generation["task_io"]["tasks"]}:
        raise ValidationFailure("V27 product evidence closure changed")
    for task_id, evidence in evidence_rows.items():
        proof_sha = proof_rows[task_id]["proof_contract_sha256"]
        if (
            evidence["proof_contract_ref"]["proof_contract_sha256"] != proof_sha
            or evidence["validator_dispatch"]["pass_predicate"]["proof_contract_sha256"] != proof_sha
        ):
            raise ValidationFailure(f"{task_id} evidence dispatch proof hash mismatch")

    for task_id, proof in proof_rows.items():
        manifest = case_rows[task_id]
        expected_runner = (
            f"RETROSPECTIVE:{task_id}:CORPUS-WK-EXE-05:ACCEPT-WK-EXE-06"
            if task_id.startswith("WK-EXE-") else f"IN-TASK:{task_id}"
        )
        case_ids = [row["case_id"] for row in manifest["cases"]]
        if (
            manifest["expanded_case_count"] != len(case_ids)
            or len(case_ids) != len(set(case_ids))
            or any(
                row["task_id"] != task_id
                or not row["case_id"].startswith(task_id + ".")
                or row["runner_binding_id"] != expected_runner
                for row in manifest["cases"]
            )
        ):
            raise ValidationFailure(f"{task_id} proof-case identity mismatch")
        case_digest = _DIGESTS._case_manifest_digest(manifest)
        projected = copy.deepcopy(proof)
        contract_digest = projected.pop("proof_contract_sha256")
        if (
            manifest["expanded_case_manifest_sha256"] != case_digest
            or proof["expanded_case_manifest_sha256"] != case_digest
            or contract_digest != _DIGESTS._task_digest(
                b"tetra.v1.roadmap.task-proof-contract.v1\0", task_id, projected
            )
        ):
            raise ValidationFailure(f"{task_id} proof closure mismatch")

    graph_rows = {
        row.get("id", row.get("task_id")): row
        for row in [
            *generation["task_graph"]["bootstrap_tasks"],
            *generation["task_graph"]["tasks"],
        ]
    }
    for task_id, proof in proof_rows.items():
        baseline = hashlib.sha256(
            _json_bytes(graph_rows[task_id], canonical=True)
        ).hexdigest()
        for case in proof["domain_failure_cases"]:
            fixture = case["fixture_binding"]
            if (
                fixture["kind"] == "STATIC_GRAPH_FIXTURE"
                and fixture["baseline_sha256"] != baseline
            ):
                raise ValidationFailure(
                    f"{task_id} domain fixture baseline is stale"
                )

    wk02 = _contract(generation["task_io"], "bootstrap_tasks", "WK-EXE-02")
    owned = {
        row["locator"] for row in wk02["paths"]
        if row.get("output_owner") == "WK-EXE-02"
    }
    if not set(EXECUTOR_PATHS).issubset(owned):
        raise ValidationFailure("WK-EXE-02 does not own the product executor paths")

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    source = "WK-EXE-02#implementation"
    descendants = _descendants(nodes, edges, order, source)
    if (
        invalidation["phase_nodes"] != nodes
        or invalidation["phase_edges"] != edges
        or invalidation["phase_topological_order"] != order
        or invalidation["phase_cycle_count"] != 0
        or successor.get("owner_task_id") != "WK-EXE-02"
        or successor.get("source_phase_id") != source
        or successor.get("next_ready_phase_id") != source
        or successor.get("prior_bootstrap_trust_reusable") is not False
        or successor.get("prior_product_evidence_reusable") is not False
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
    ):
        raise ValidationFailure("V27 successor invalidation closure mismatch")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    return {
        "ready_phase_count": 1,
        "repository_local_phase_ids": ["WK-EXE-02#implementation"],
        "waiting_external_capabilities": [
            "CAP-NATIVE-SOURCE-CAPTURE-V1",
            _DIGESTS.CAPABILITY_V2,
        ],
        "proof_ref_mismatch_count": len(_proof_ref_mismatches(generation)),
        "authority_repair_owner_task_id": "WK-EXE-02",
        "prior_bootstrap_trust_reusable": False,
        "prior_product_evidence_reusable": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V27 execution-owner projection\n\n"
        "V27 preserves immutable V26, removes the incorrect WK-EXE-05 product "
        "runner binding, and binds every product mutation command to the "
        "WK-EXE-02 roadmap executor. The exact descendant closure from "
        "WK-EXE-02 is invalidated; no prior bootstrap trust or product evidence "
        "is reusable.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v28",
        "generation": "product-orchestration-v27",
        "active_pointer": ACTIVE_POINTER,
        "entries": [{
            "path": path,
            "kind": "FILE",
            "authority_class": (
                "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"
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
        "schema": "tetra.v1.roadmap.output-content-registry.v26",
        "generation": "product-orchestration-v27",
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
        "schema": "tetra.v1.roadmap.generation-closure.v25",
        "generation": "product-orchestration-v27",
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
        b"tetra-product-orchestration-v27\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "WK-EXE-02",
        "authority_repair_ready_phase_id": "WK-EXE-02#implementation",
        "prior_bootstrap_trust_reusable": False,
        "prior_product_evidence_reusable": False,
    })
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v30",
        "manifest_version": 27,
        "generation": "product-orchestration-v27",
        "active": True,
        "predecessor": {
            "path": V26_POINTER,
            "sha256": V26_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V27 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V27 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V27 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V27 active manifest is not canonical JSON")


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
                "authoritative V27 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V27 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v27-stage-", dir=root))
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
            raise ValidationFailure("published V27 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V27 execution-owner renderer"
    )
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, TypeError, ValueError) as error:
        print(f"product-orchestration-v27: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
