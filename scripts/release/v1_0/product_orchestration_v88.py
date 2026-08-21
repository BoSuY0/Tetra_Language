#!/usr/bin/env python3
"""Publish V88 with the exact V1-042S seccomp callsite cap."""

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
    """The V88 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V87_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v87.py"
V87_POINTER = "docs/contracts/release/v1-authority-manifest.v87.json"
V87_POINTER_SHA256 = (
    "66eb9d10dc3d83258f0eceb7a884856ef8784beb1d744c5957e27b6a82c4298d"
)
TASK_ID = "V1-042S"
SOURCE_PHASE = "V1-042S#implementation"
NEXT_READY_PHASE = SOURCE_PHASE
BASE_ARCHITECTURE_PATH = "docs/architecture/seccomp_policy_compiler_v2.md"
PRIOR_SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_seccomp_terminal_manifest_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "seccomp_policy_compiler_v2_callsite_cap_successor_v1.md"
)
ACTIVE_CHAIN = "C17->L14->S3->X3->Y2->V3"
CALLSITE_CAP = 272
CALLSITE_INVENTORY = {
    "C1_C4_BASE": 8,
    "C5_C7_TERMINAL_AND_BASE": 34,
    "C5_NON_MESSAGE": 73,
    "C6_NON_MESSAGE": 36,
    "C7_NON_MESSAGE": 112,
    "HOST": 9,
}
NORMATIVE_PROJECTION = """\
schema=tetra.security.seccomp-policy-compiler.v2-callsite-cap-successor.v1
decision=ADR-SECCOMP-COMPILER-V2-CALLSITE-CAP-SUCCESSOR-V1
status=ACTIVE_NORMATIVE_SUCCESSOR
owner=V1-100
supersedes_exact=ADR-SECCOMP-COMPILER-V2:CALLSITES_256
preserves=ADR-SECCOMP-COMPILER-V2-W2-CAP-SUCCESSOR-V1,ADR-SECCOMP-COMPILER-V2-R2-CAP-SUCCESSOR-V1,CONTROL_SEAL_SECCOMP_TERMINAL_MANIFEST_SUCCESSOR_V1,ADR-SECCOMP-COMPILER-V2:ALL_OTHER_REQUIREMENTS
callsite_cap=272
callsite_inventory=C1_C4_BASE_8,C5_C7_TERMINAL_AND_BASE_34,C5_NON_MESSAGE_73,C6_NON_MESSAGE_36,C7_NON_MESSAGE_112,HOST_9
rule_cap=512
source_cap=256
tuple_row_cap=2048
compatibility_fallback=FORBIDDEN
invalidation_source=V1-042S#implementation
"""

IMPLEMENTATION_CLAUSE = (
    " Apply ADR-SECCOMP-COMPILER-V2-CALLSITE-CAP-SUCCESSOR-V1 exactly. "
    "The symbolic template and resolved-role callsite cap is 272, not 256. "
    "Bind the exact complete inventory: 8 C1-C4 base, 34 C5-C7 terminal and "
    "base, 73 C5 non-message, 36 C6 non-message, 112 C7 non-message and 9 "
    "Host callsites. Reject 273 callsites, any omitted or reused physical "
    "callsite, a generic syscall-number or IP substitute, cap negotiation and "
    "fallback to an artifact produced under the historical cap. Preserve "
    "every other active seccomp resource and semantic bound."
)
NEGATIVE_CLAUSE = (
    " Reject the historical 256-callsite cap as an active V1-042S bound; a "
    "template or resolved role with more than 272 callsites; a receipt that "
    "declares or implies another cap; any omission, duplication, reordering, "
    "grouping or cross-role reuse of a required physical callsite; a generic "
    "IP range, syscall-only allowance, runtime comparison, restamp, cap "
    "negotiation, compatibility fallback or promotion of an old-cap artifact."
)
DONE_SUFFIX = (
    " The exact final template contains 272 physical callsites in the active "
    "8/34/73/36/112/9 inventory. The compiler, independent oracle, finalizer "
    "and validator enforce 272 as the callsite cap and reject 273 without "
    "weakening another active seccomp bound."
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v88"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v88"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v88.json",
    "docs/contracts/release/v1-roadmap-task-io.v88.json",
    "docs/contracts/release/v1-external-capabilities.v87.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v87.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v88.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v88.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v90.json",
    "docs/contracts/release/v1-roadmap-coverage.v88.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v87.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v88.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v87.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v86.json",
    (
        "docs/plans/2026-08-22-tetra-v1-product-orchestration-v88-"
        "v1-042s-seccomp-callsite-cap-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v88.json",
    "docs/contracts/release/v1-authority-manifest.v88.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V87_POINTER,
    "scripts/release/v1_0/product_orchestration_v87.py",
    "scripts/release/v1_0/validate-v1-roadmap-v87.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v87_v1_042s_seccomp_terminal_manifest_"
        "successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v88.py",
    "scripts/release/v1_0/validate-v1-roadmap-v88.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v88_v1_042s_seccomp_callsite_cap_"
        "successor_test.py"
    ),
    BASE_ARCHITECTURE_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v88-transaction.json"


def _load_v87_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v87_for_v88", V87_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V87 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V87 = _load_v87_module()
_BASE = _V87._BASE
_PHASE_PROJECTION = _V87._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V87.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V87._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V87._load(root, relative)


def write_contract_sources(root: Path) -> dict[str, Any]:
    validate_callsite_cap_successor(root)
    return {"mode": "write-contracts", "status": "current", "written": []}


def validate_callsite_cap_successor(
    root: Path, payload: str | None = None
) -> None:
    base = (root / BASE_ARCHITECTURE_PATH).read_text(encoding="utf-8")
    if "callsites                          <= 256" not in base:
        raise ValidationFailure("immutable 256-callsite predecessor drifted")
    if sum(CALLSITE_INVENTORY.values()) != CALLSITE_CAP:
        raise ValidationFailure("V88 callsite inventory arithmetic drifted")
    text = (
        (root / SUCCESSOR_PATH).read_text(encoding="utf-8")
        if payload is None
        else payload
    )
    begin = "<!-- BEGIN SECCOMP_POLICY_COMPILER_V2_CALLSITE_CAP_SUCCESSOR_V1 -->\n```text\n"
    end = "```\n<!-- END SECCOMP_POLICY_COMPILER_V2_CALLSITE_CAP_SUCCESSOR_V1 -->"
    if text.count(begin) != 1 or text.count(end) != 1:
        raise ValidationFailure("V88 callsite-cap normative projection is absent")
    projection = text.split(begin, 1)[1].split(end, 1)[0]
    if projection != NORMATIVE_PROJECTION:
        raise ValidationFailure("V88 callsite-cap normative projection drifted")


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
        ("product-orchestration-v87", "product-orchestration-v88"),
        ("tetra.v1.roadmap.task-graph.v87", "tetra.v1.roadmap.task-graph.v88"),
        ("tetra.v1.roadmap.task-io.v87", "tetra.v1.roadmap.task-io.v88"),
        ("tetra.v1.external-capabilities.v86", "tetra.v1.external-capabilities.v87"),
        (
            "tetra.v1.roadmap.evidence-contracts.v86",
            "tetra.v1.roadmap.evidence-contracts.v87",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v87",
            "tetra.v1.roadmap.proof-registry.v88",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v87",
            "tetra.v1.roadmap.proof-case-manifest.v88",
        ),
        ("tetra.v1.roadmap.proof-cases.v87", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v89", "tetra.v1.invalidation-graph.v90"),
        ("tetra.v1.roadmap.coverage.v87", "tetra.v1.roadmap.coverage.v88"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v86",
            "tetra.v1.roadmap.local-output-contract-catalog.v87",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v87",
            "tetra.v1.roadmap-authority-registry.v88",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v86",
            "tetra.v1.roadmap.output-content-registry.v87",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v85",
            "tetra.v1.roadmap.generation-closure.v86",
        ),
        ("tetra.v1.authority-manifest.v87", "tetra.v1.authority-manifest.v88"),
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
    return _V87._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V87._descendants(nodes, edges, order, source)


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


def _repair_callsite_cap_authority(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    base_marker = "E:" + BASE_ARCHITECTURE_PATH
    successor_marker = "E:" + SUCCESSOR_PATH
    prior_marker = "E:" + PRIOR_SUCCESSOR_PATH
    if (
        files.count(base_marker) != 1
        or files.count(prior_marker) != 1
        or successor_marker in files
    ):
        raise ValidationFailure("V87 callsite-cap source boundary drifted")
    files.insert(files.index(prior_marker) + 1, successor_marker)

    implementation = detail["implement"][2]
    old_forbidden = detail["forbidden"]
    old_done = detail["done"]
    if (
        IMPLEMENTATION_CLAUSE in implementation
        or NEGATIVE_CLAUSE in old_forbidden
        or DONE_SUFFIX in old_done
        or ACTIVE_CHAIN not in implementation
    ):
        raise ValidationFailure("V87 callsite-cap task text drifted")
    detail["implement"][2] = implementation + IMPLEMENTATION_CLAUSE
    detail["forbidden"] = old_forbidden + NEGATIVE_CLAUSE
    detail["done"] = old_done + DONE_SUFFIX

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"] for row in task["paths"]}
    if (
        BASE_ARCHITECTURE_PATH not in paths
        or PRIOR_SUCCESSOR_PATH not in paths
        or SUCCESSOR_PATH in paths
    ):
        raise ValidationFailure("V87 callsite-cap task input drifted")
    task["paths"].append(_authority_read_path(SUCCESSOR_PATH))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V87 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V87 task evidence contract drifted")
    task["evidence_requirements"][-1] = detail["done"]

    _V87._V86._V85._V84._V83._regenerate_input_family(generation)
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
        raise ValidationFailure("V87 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V87 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V87 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v88",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V87.load_generation(root)
    _V87.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v88"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v88",
        "task_io": "tetra.v1.roadmap.task-io.v88",
        "capabilities": "tetra.v1.external-capabilities.v87",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v87",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v88",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v88",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v87"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v88"}
        )
    _repair_callsite_cap_authority(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V88 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v90",
        "generation": "product-orchestration-v88",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "SECCOMP_POLICY_COMPILER_V2_CALLSITE_CAP_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_EXACT_CALLSITE_INVENTORY_EXCEEDS_ACTIVE_CAP",
            "observed_failure_codes": [
                "V1_042S_EXACT_PHYSICAL_CALLSITE_COUNT_272",
                "V1_042S_ACTIVE_CALLSITE_CAP_256",
                "V1_042S_C7_NAMED_OPERATION_EXPANSION_REQUIRES_112_CALLSITES",
                "V1_042S_OLD_CAP_REQUIRES_FORBIDDEN_OMISSION_OR_REUSE",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "seccomp_policy_compiler_v2_callsite_cap_272",
                "seccomp_policy_compiler_v2_exact_inventory_272",
                "seccomp_policy_compiler_v2_reject_callsite_273",
                "seccomp_policy_compiler_v2_preserved_resource_limits",
                "seccomp_policy_compiler_v2_proof_input_closure",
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
        raise ValidationFailure("WK-EXE-02 V88 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V88 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V88 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V88 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V88 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V88 {key} digest closure drifted")

    predecessor = _V87.load_generation(root)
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
    if input_delta != 1 or output_delta != 0:
        raise ValidationFailure("V88 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 3:
        raise ValidationFailure("V88 V1-042S proof-case delta is not three")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V88 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V88 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v88"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V88 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V88 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V88 V1-023I command lost scoped registry")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    validate_callsite_cap_successor(root)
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
        raise ValidationFailure("V88 successor input task set is not exact")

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
        raise ValidationFailure("V88 V1-042S callsite-cap authority drifted")
    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    if paths.get(SUCCESSOR_PATH) != _authority_read_path(SUCCESSOR_PATH):
        raise ValidationFailure("V88 task successor input drifted")
    if task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V88 task negative contract drifted")
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V88 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V88 proof/evidence text projection drifted")


def _validate_invalidation(generation: dict[str, Any]) -> None:
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v90"
        or invalidation.get("generation") != "product-orchestration-v88"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "SECCOMP_POLICY_COMPILER_V2_CALLSITE_CAP_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_EXACT_CALLSITE_INVENTORY_EXCEEDS_ACTIVE_CAP"
        or successor.get("observed_failure_codes")
        != [
            "V1_042S_EXACT_PHYSICAL_CALLSITE_COUNT_272",
            "V1_042S_ACTIVE_CALLSITE_CAP_256",
            "V1_042S_C7_NAMED_OPERATION_EXPANSION_REQUIRES_112_CALLSITES",
            "V1_042S_OLD_CAP_REQUIRES_FORBIDDEN_OMISSION_OR_REUSE",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("repaired_authority_locators") != list(OUTPUT_ORDER)
        or successor.get("repaired_contract_fields")
        != [
            "seccomp_policy_compiler_v2_callsite_cap_272",
            "seccomp_policy_compiler_v2_exact_inventory_272",
            "seccomp_policy_compiler_v2_reject_callsite_273",
            "seccomp_policy_compiler_v2_preserved_resource_limits",
            "seccomp_policy_compiler_v2_proof_input_closure",
        ]
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V88 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V88 invalidated retained phase {retained}")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if (
        hashlib.sha256((root / V87_POINTER).read_bytes()).hexdigest()
        != V87_POINTER_SHA256
    ):
        raise ValidationFailure("immutable Product V87 predecessor drift")
    if generation.get("generation") != "product-orchestration-v88":
        raise ValidationFailure("V88 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v88",
        "task_io": "tetra.v1.roadmap.task-io.v88",
        "capabilities": "tetra.v1.external-capabilities.v87",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v87",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v88",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v88",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v87"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V88 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v88":
            raise ValidationFailure(f"V88 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V87 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    _validate_invalidation(generation)
    expected = _build_generation(root)
    if generation != expected:
        raise ValidationFailure("V88 generation differs from the exact successor")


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
        "# Tetra v1 Product Orchestration V88 seccomp callsite-cap repair\n\n"
        "V88 preserves immutable V87 and completed work outside the V1-042S "
        "descendant closure. It replaces the incompatible 256-callsite "
        "resource bound with the exact 272-callsite cap required by the "
        "complete active inventory. Every other seccomp bound remains exact.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v88",
            "generation": "product-orchestration-v88",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v87",
            "generation": "product-orchestration-v88",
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
            "schema": "tetra.v1.roadmap.generation-closure.v86",
            "generation": "product-orchestration-v88",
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
        b"tetra-product-orchestration-v88\0"
        + b"".join(
            bytes.fromhex(row["sha256"])
            for row in [*content_rows, *source_rows]
        )
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes(
        {
            "schema": "tetra.v1.authority-manifest.v88",
            "manifest_version": 88,
            "generation": "product-orchestration-v88",
            "active": True,
            "predecessor": {
                "path": V87_POINTER,
                "sha256": V87_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V88 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V88 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V88 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V88 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V87._matches_output(path, expected)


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
                "authoritative V88 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}

    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V88 transaction requires manual audit")
    stage = Path(
        tempfile.mkdtemp(prefix=".product-orchestration-v88-stage-", dir=root)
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
                "published V88 member differs: " + ", ".join(stale)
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
            "Product Orchestration V88 seccomp callsite-cap successor "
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
        print(f"product-orchestration-v88: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
