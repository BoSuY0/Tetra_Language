#!/usr/bin/env python3
"""Publish V70 with an explicit V1-042S runtime-input closure."""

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
    """The V70 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V69_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v69.py"
V69_POINTER = "docs/contracts/release/v1-authority-manifest.v69.json"
V69_POINTER_SHA256 = (
    "853439bde51d2c30702e3c4fdb7d5f8305fdf8324e5d8d1c83a6ce2b14c58804"
)
TASK_ID = "V1-042S"
SOURCE_PHASE = "V1-042S#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
DECISION_PATH = (
    ".workflow/tetra-v1-roadmap-ultra-rearchitecture/decisions/"
    "ADR-CONTROL-SEAL-EVIDENCE-V1.md"
)
PRIOR_SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_seccomp_producer_lineage_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_runtime_input_closure_successor_v1.md"
)
C3_PATH = "docs/contracts/release/control-seal-capture-contract.v3.schema.json"
C3_SHA256 = "77c0fd4ad2d8eb6076f8028e31a50cc1b6667790b5ba0e426060860ed0a245ab"
C4_PATH = "docs/contracts/release/control-seal-capture-contract.v4.schema.json"

OLD_CHAIN = "C3->L2->S3->X3->Y2->V3"
ACTIVE_CHAIN = "C4->L2->S3->X3->Y2->V3"
RUNTIME_IMPLEMENTATION_CLAUSE = (
    " Use the exact C4 descriptor-only runtime-input closure. Authenticate the "
    "interactive trace authority on fd4, replay the candidate, worker and "
    "controller ELFs, policy template, call-site manifest, compiler receipt, "
    "sealed 32-object bundle, three resolved policies, final seccomp receipt, "
    "RTM manifest and RTM link evidence before launch, and pass children only "
    "their immutable image closure plus distinct fd3. The independent "
    "validator must receive Y2 plus the same static closure and must replay it "
    "without a path or producer verdict."
)
RUNTIME_NEGATIVE_CLAUSE = (
    " Do not consume a pre-authored trace pair before the bound child pidfds "
    "exist, omit or infer a runtime-closure descriptor, use a repository path "
    "instead of its declared fd, hide an executable, policy, RTM or verifier "
    "provider, or claim the acceptance-runtime call-site fixture as final "
    "application capture evidence."
)
RESIDUAL_NONCLAIM = (
    "The checked-in call-site ELF and its policies are acceptance-runtime "
    "evidence only; a later same-commit live application capture, "
    "Kernel/root-compromise resistance, and external promotion remain later "
    "evidence claims."
)

PRODUCER_ARGV = [
    "tetra-control-seal-capture-v4",
    "--contract-fd", "3",
    "--trace-authority-fd", "4",
    "--candidate-elf-fd", "5",
    "--worker-elf-fd", "6",
    "--controller-elf-fd", "7",
    "--policy-template-fd", "8",
    "--callsite-manifest-fd", "9",
    "--compiler-receipt-fd", "10",
    "--seccomp-object-bundle-fd", "11",
    "--candidate-policy-fd", "12",
    "--worker-policy-fd", "13",
    "--controller-policy-fd", "14",
    "--seccomp-final-fd", "15",
    "--rtm-manifest-fd", "16",
    "--rtm-link-evidence-fd", "17",
    "--output-fd", "18",
]
VALIDATOR_ARGV = [
    "tetra-control-seal-verify-v4",
    "--raw-evidence-fd", "3",
    "--contract-fd", "4",
    "--candidate-elf-fd", "5",
    "--worker-elf-fd", "6",
    "--controller-elf-fd", "7",
    "--policy-template-fd", "8",
    "--callsite-manifest-fd", "9",
    "--compiler-receipt-fd", "10",
    "--seccomp-object-bundle-fd", "11",
    "--candidate-policy-fd", "12",
    "--worker-policy-fd", "13",
    "--controller-policy-fd", "14",
    "--seccomp-final-fd", "15",
    "--rtm-manifest-fd", "16",
    "--rtm-link-evidence-fd", "17",
    "--verdict-fd", "18",
]
RUNTIME_INPUT_REQUIRED_OPTIONS = tuple(PRODUCER_ARGV[1::2])
VALIDATOR_REQUIRED_OPTIONS = tuple(VALIDATOR_ARGV[1::2])

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v70"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v70"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v70.json",
    "docs/contracts/release/v1-roadmap-task-io.v70.json",
    "docs/contracts/release/v1-external-capabilities.v69.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v69.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v70.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v70.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v72.json",
    "docs/contracts/release/v1-roadmap-coverage.v70.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v69.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v70.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v69.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v68.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v70-"
        "v1-042s-runtime-input-closure-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v70.json",
    "docs/contracts/release/v1-authority-manifest.v70.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V69_POINTER,
    "scripts/release/v1_0/product_orchestration_v69.py",
    "scripts/release/v1_0/validate-v1-roadmap-v69.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v69_v1_042s_seccomp_producer_lineage_"
        "successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v70.py",
    "scripts/release/v1_0/validate-v1-roadmap-v70.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v70_v1_042s_runtime_input_closure_"
        "successor_test.py"
    ),
    DECISION_PATH,
    C3_PATH,
    C4_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v70-transaction.json"


def _load_v69_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v69_for_v70", V69_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V69 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V69 = _load_v69_module()
_BASE = _V69._BASE
_PHASE_PROJECTION = _V69._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V69.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V69._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V69._load(root, relative)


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
        ("product-orchestration-v69", "product-orchestration-v70"),
        ("tetra.v1.roadmap.task-graph.v69", "tetra.v1.roadmap.task-graph.v70"),
        ("tetra.v1.roadmap.task-io.v69", "tetra.v1.roadmap.task-io.v70"),
        ("tetra.v1.external-capabilities.v68", "tetra.v1.external-capabilities.v69"),
        (
            "tetra.v1.roadmap.evidence-contracts.v68",
            "tetra.v1.roadmap.evidence-contracts.v69",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v69",
            "tetra.v1.roadmap.proof-registry.v70",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v69",
            "tetra.v1.roadmap.proof-case-manifest.v70",
        ),
        ("tetra.v1.roadmap.proof-cases.v69", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v71", "tetra.v1.invalidation-graph.v72"),
        ("tetra.v1.roadmap.coverage.v69", "tetra.v1.roadmap.coverage.v70"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v68",
            "tetra.v1.roadmap.local-output-contract-catalog.v69",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v69",
            "tetra.v1.roadmap-authority-registry.v70",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v68",
            "tetra.v1.roadmap.output-content-registry.v69",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v67",
            "tetra.v1.roadmap.generation-closure.v68",
        ),
        ("tetra.v1.authority-manifest.v69", "tetra.v1.authority-manifest.v70"),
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
    return _V69._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V69._descendants(nodes, edges, order, source)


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


def _repair_runtime_input_closure(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    predecessor_marker = "E:" + PRIOR_SUCCESSOR_PATH
    new_markers = ["E:" + C4_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(predecessor_marker) != 1 or any(row in files for row in new_markers):
        raise ValidationFailure("V69 runtime-input successor source boundary drifted")
    insert_at = files.index(predecessor_marker) + 1
    files[insert_at:insert_at] = new_markers

    implementation = detail["implement"][2]
    if implementation.count(OLD_CHAIN) != 1 or "before C3 consumes" not in implementation:
        raise ValidationFailure("V69 active C3 implementation text drifted")
    implementation = implementation.replace(OLD_CHAIN, ACTIVE_CHAIN)
    implementation = implementation.replace("before C3 consumes", "before C4 consumes")
    detail["implement"][2] = implementation + RUNTIME_IMPLEMENTATION_CLAUSE

    old_done = detail["done"]
    if old_done.count("C3/L2/S3/X3/Y2/V3") != 1:
        raise ValidationFailure("V69 C3 done claim drifted")
    detail["done"] = old_done.replace(
        "C3/L2/S3/X3/Y2/V3", "C4/L2/S3/X3/Y2/V3"
    ) + (
        " The descriptor-only producer and validator both bind the explicit "
        "runtime-input closure; the acceptance-runtime fixture is never "
        "promoted as an application capture."
    )
    old_forbidden = detail["forbidden"]
    detail["forbidden"] = old_forbidden + RUNTIME_NEGATIVE_CLAUSE
    detail["residual_nonclaims"] = [RESIDUAL_NONCLAIM]

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C4_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V69 already binds V70 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V69 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V69 task aggregate evidence requirement drifted")
    task["evidence_requirements"][-1] = detail["done"]

    _V69._V68._V67._V66._V65._V64._V63._regenerate_input_family(
        generation, TASK_ID
    )
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    for claim in proof["done_claims"]:
        claim["input_locator_ids"] = copy.deepcopy(read_inputs)
        if claim["claim_kind"] == "TASK_AGGREGATE":
            claim["summary"] = detail["done"]
            claim["provenance_text_sha256"] = hashlib.sha256(
                detail["done"].encode("utf-8")
            ).hexdigest()
    first_rule = proof["forbidden_rules"][0]
    if first_rule["summary"] != old_forbidden:
        raise ValidationFailure("V69 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V69 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V69 evidence aggregate requirement drifted")
    evidence["evidence_requirements"][-1] = detail["done"]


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
        "generation": "product-orchestration-v70",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V69.load_generation(root)
    _V69.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v70"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v70",
        "task_io": "tetra.v1.roadmap.task-io.v70",
        "capabilities": "tetra.v1.external-capabilities.v69",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v69",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v70",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v70",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v69"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v70"}
        )
    _repair_runtime_input_closure(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V70 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v72",
        "generation": "product-orchestration-v70",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "CONTROL_SEAL_RUNTIME_INPUT_CLOSURE_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_RUNTIME_INPUT_AND_TRACE_CAUSAL_CLOSURE_MISSING",
            "observed_failure_codes": [
                "V1_042S_C3_ROLE_ELF_INPUTS_ABSENT",
                "V1_042S_C3_TRACE_RECEIPT_PRECEDES_BOUND_CHILD_PIDFDS",
                "V1_042S_V3_INDEPENDENT_VALIDATOR_INPUTS_ABSENT",
                "V1_042S_TESTDATA_ELF_NOT_LIVE_ROLE_LINEAGE",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_c4_runtime_input_closure",
                "control_seal_trace_authority_request_response_order",
                "control_seal_validator_static_input_closure",
                "control_seal_acceptance_runtime_nonclaim",
                "control_seal_proof_input_closure",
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
        raise ValidationFailure("WK-EXE-02 V70 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V70 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V70 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V70 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V70 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V70 {key} digest closure drifted")

    predecessor = _V69.load_generation(root)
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
    if input_delta != 2 or output_delta != 0:
        raise ValidationFailure("V70 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 6:
        raise ValidationFailure("V70 V1-042S proof-case delta is not six")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V70 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V70 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v70"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V70 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V70 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V70 V1-023I command lost scoped registry")


def _validate_runtime_schema(root: Path) -> None:
    if hashlib.sha256((root / C3_PATH).read_bytes()).hexdigest() != C3_SHA256:
        raise ValidationFailure("immutable C3 predecessor drifted")
    schema = _load(root, C4_PATH)
    properties = schema.get("properties", {})
    required = schema.get("required", [])
    digest_fields = {
        "trace_authority_identity_sha256",
        "candidate_elf_sha256",
        "worker_elf_sha256",
        "controller_elf_sha256",
        "policy_template_sha256",
        "terminal_callsite_manifest_sha256",
        "seccomp_compiler_receipt_sha256",
        "seccomp_object_bundle_sha256",
        "candidate_seccomp_profile_sha256",
        "worker_seccomp_profile_sha256",
        "controller_seccomp_profile_sha256",
        "seccomp_v2_final_receipt_sha256",
        "rtm_manifest_sha256",
        "rtm_link_evidence_sha256",
    }
    producer = properties.get("producer_argv", {}).get("const")
    validator = properties.get("validator_argv", {}).get("const")
    closure = properties.get("runtime_input_closure_profile", {}).get("const", {})
    trace = properties.get("trace_authority_channel_profile", {}).get("const", {})
    rows = closure.get("rows", [])
    if (
        schema.get("additionalProperties") is not False
        or properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v4"
        or not digest_fields.issubset(required)
        or not digest_fields.issubset(properties)
        or producer != PRODUCER_ARGV
        or validator != VALIDATOR_ARGV
        or tuple(producer[1::2]) != RUNTIME_INPUT_REQUIRED_OPTIONS
        or tuple(validator[1::2]) != VALIDATOR_REQUIRED_OPTIONS
        or closure.get("descriptor_count") != 14
        or closure.get("static_input_descriptor_count") != 13
        or [row.get("fd") for row in rows] != list(range(4, 18))
        or closure.get("surplus_descriptors") != "FORBIDDEN"
        or closure.get("path_fallback") != "FORBIDDEN"
        or trace.get("fd") != 4
        or trace.get("transport")
        != "AF_UNIX_SOCK_SEQPACKET_CLOEXEC_PASSCRED_SCM_RIGHTS"
        or trace.get("request_count") != 2
        or trace.get("response_count") != 2
        or trace.get("request_right_role") != "PIDFD"
        or trace.get("retry") != "FORBIDDEN"
    ):
        raise ValidationFailure("C4 runtime-input closure schema drifted")


def _validate_successor_contract(root: Path, generation: dict[str, Any]) -> None:
    _validate_runtime_schema(root)
    graph_ids = {
        task["id"]
        for task in generation["task_graph"]["tasks"]
        if "E:" + SUCCESSOR_PATH in task["authored_task_detail"]["files"]
        or "E:" + C4_PATH in task["authored_task_detail"]["files"]
    }
    io_ids = {
        task["task_id"]
        for task in generation["task_io"]["tasks"]
        if any(
            row["locator"] in {SUCCESSOR_PATH, C4_PATH} for row in task["paths"]
        )
    }
    if graph_ids != {TASK_ID} or io_ids != {TASK_ID}:
        raise ValidationFailure("V70 successor input task set is not exact")
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    if (
        "E:" + C3_PATH not in detail["files"]
        or "E:" + C4_PATH not in detail["files"]
        or "E:" + SUCCESSOR_PATH not in detail["files"]
        or ACTIVE_CHAIN not in detail["implement"][2]
        or OLD_CHAIN in detail["implement"][2]
        or RUNTIME_IMPLEMENTATION_CLAUSE not in detail["implement"][2]
        or RUNTIME_NEGATIVE_CLAUSE not in detail["forbidden"]
        or detail["residual_nonclaims"] != [RESIDUAL_NONCLAIM]
    ):
        raise ValidationFailure("V70 V1-042S authored runtime closure drifted")
    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (C4_PATH, SUCCESSOR_PATH):
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V70 task input drifted: {locator}")
    if not task["negative_tests"] or task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V70 task negative contract drifted")
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V70 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V70 proof/evidence text projection drifted")
    _V69._validate_successor_contract(root, generation)


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V69_POINTER).read_bytes()).hexdigest() != V69_POINTER_SHA256:
        raise ValidationFailure("immutable Product V69 predecessor drift")
    if generation.get("generation") != "product-orchestration-v70":
        raise ValidationFailure("V70 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v70",
        "task_io": "tetra.v1.roadmap.task-io.v70",
        "capabilities": "tetra.v1.external-capabilities.v69",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v69",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v70",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v70",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v69",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V70 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v70":
            raise ValidationFailure(f"V70 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure("stale V69 authority locator remains: " + ", ".join(stale))
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V69._V68._V67._V66._V65._V64._validate_repair(generation)
        _V69._V68._V67._V66._V65._V64._V63._validate_affected_tasks(generation)
        _V69._V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(generation)
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v72"
        or invalidation.get("generation") != "product-orchestration-v70"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_RUNTIME_INPUT_CLOSURE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_RUNTIME_INPUT_AND_TRACE_CAUSAL_CLOSURE_MISSING"
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("repaired_authority_locators") != list(OUTPUT_ORDER)
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V70 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V70 invalidated retained phase {retained}")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"][
        "invalidated_phase_ids"
    ]
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    return {
        "ready_phase_count": 1,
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
        "# Tetra v1 Product Orchestration V70 runtime-input closure repair\n\n"
        "V70 preserves immutable V69 and completed work outside the V1-042S "
        "descendant closure. C4 keeps protocol ABI 3 but replaces the "
        "impossible C3 process boundary with explicit candidate, worker, "
        "controller, seccomp, RTM and validator inputs plus an authenticated "
        "pidfd-before-receipt trace-authority exchange. The independent "
        "validator receives the same static closure. The checked-in ELF remains "
        "acceptance-runtime evidence, not final application capture evidence. "
        "C3 and all prior manifests remain immutable historical inputs.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v70",
            "generation": "product-orchestration-v70",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v69",
            "generation": "product-orchestration-v70",
            "rows": output_rows,
            "row_count": len(output_rows),
        }
    )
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
    values[OUTPUT_ORDER[11]] = _json_bytes(
        {
            "schema": "tetra.v1.roadmap.generation-closure.v68",
            "generation": "product-orchestration-v70",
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
        b"tetra-product-orchestration-v70\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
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
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v70",
            "manifest_version": 70,
            "generation": "product-orchestration-v70",
            "active": True,
            "predecessor": {
                "path": V69_POINTER,
                "sha256": V69_POINTER_SHA256,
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
        },
        canonical=True,
    )
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER:
        raise ValidationFailure("partial or reordered V70 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V70 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V70 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V70 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V69._matches_output(path, expected)


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [
            path for path, data in outputs.items() if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure(
                "authoritative V70 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V70 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v70-stage-", dir=root))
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
            path for path, data in outputs.items() if not _matches_output(root / path, data)
        ]
        if stale:
            raise ValidationFailure("published V70 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V70 control-seal successor renderer"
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
        StopIteration,
        TypeError,
        ValueError,
    ) as error:
        print(f"product-orchestration-v70: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
