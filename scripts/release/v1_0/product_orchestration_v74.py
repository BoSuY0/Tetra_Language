#!/usr/bin/env python3
"""Publish V74 with the exact V1-042S execution-identity closure."""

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
    """The V74 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V73_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v73.py"
V73_POINTER = "docs/contracts/release/v1-authority-manifest.v73.json"
V73_POINTER_SHA256 = (
    "933faa5ef7a984b51eaf89c802f2bf55aef94bb89a49a71f34d0da0ee13ec000"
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
    "control_seal_raw_output_envelope_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_execution_identity_closure_successor_v1.md"
)
C7_PATH = "docs/contracts/release/control-seal-capture-contract.v7.schema.json"
C7_SHA256 = "77250155984bbdea1dfaf14f1a0f39aba90ca73128beefbbe79cd2f6980e15cb"
C8_PATH = "docs/contracts/release/control-seal-capture-contract.v8.schema.json"
L4_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v4.schema.json"
)
L4_SHA256 = (
    "329e3f5c38bfe1fd8f300a9235ff2c0d51fee5056e406c1884e96eb87cd5280b"
)

OLD_CHAIN = "C7->L4->S3->X3->Y2->V3"
ACTIVE_CHAIN = "C8->L4->S3->X3->Y2->V3"
BOUND_IDENTITY_FIELDS = (
    "attempt_binding_sha256",
    "execution_generation_id",
    "head_commit",
    "source_tree_sha256",
    "capture_producer_binding_sha256",
    "validator_executable_binding_sha256",
)
IDENTITY_IMPLEMENTATION_CLAUSE = (
    " Bind attempt_binding_sha256, execution_generation_id, head_commit, "
    "source_tree_sha256, dirty=false, capture_producer_binding_sha256 and "
    "validator_executable_binding_sha256 in the exact canonical C8 contract. "
    "The capture producer must hash its exact current executable bytes and "
    "match capture_producer_binding_sha256. The controller must hash its exact "
    "current executable bytes and match controller_elf_sha256. The independent "
    "validator must hash its exact current executable bytes and match "
    "validator_executable_binding_sha256. Project the same attempt, generation "
    "and clean source identity through L4, Y2 and V3 without a pathname, "
    "repository discovery, self-report, compatibility fallback or substitution. "
    "Launch the producer and validator with execveat from their exact sealed "
    "executable object on fd19 and preserve that object read-only for the "
    "runtime hash check."
)
IDENTITY_NEGATIVE_CLAUSE = (
    " Do not accept a missing, zero, malformed, changed or unequal attempt "
    "binding, execution generation, head commit, source-tree digest, capture "
    "producer binding or validator executable binding; dirty=true; a capture "
    "producer whose exact executable bytes do not match the C8 binding; a "
    "controller whose exact executable bytes do not match controller_elf_sha256; "
    "a validator whose exact executable bytes do not match the C8 binding; any "
    "L4, Y2 or V3 identity projection mismatch; pathname fallback; repository "
    "discovery; self-reported executable identity; an absent, unsealed, writable "
    "or substituted fd19 executable; launch from an object other than fd19; or "
    "compatibility fallback."
)

PRODUCER_ARGV = [
    "tetra-control-seal-capture-v8",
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
    "--current-executable-fd", "19",
]
VALIDATOR_ARGV = [
    "tetra-control-seal-verify-v8",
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
    "--current-executable-fd", "19",
]
RUNTIME_INPUT_REQUIRED_OPTIONS = tuple(PRODUCER_ARGV[1::2])
VALIDATOR_REQUIRED_OPTIONS = tuple(VALIDATOR_ARGV[1::2])
RAW_OUTPUT_ENVELOPE_PROFILE = {
    "name": "ControlSealRawEvidenceOutputEnvelopeV1",
    "abi": 1,
    "producer_fd": 18,
    "validator_fd": 3,
    "producer_output_kind": "NEW_SEALABLE_REGULAR",
    "validator_input_kind": "SEALED_READ_ONLY_REGULAR",
    "producer_to_validator_handoff": "SEALED_FD18_REBOUND_READ_ONLY_AS_FD3",
    "path_fallback": "FORBIDDEN",
    "header_bytes": 4096,
    "total_bytes_u64": "3579904",
    "raw_bundle_offset_u64": "4096",
    "raw_bundle_bytes_u64": "3510272",
    "y2_offset_u64": "3514368",
    "y2_slot_bytes_u64": "65536",
    "y2_logical_bytes_min_u64": "1",
    "y2_logical_bytes_max_u64": "65536",
    "y2_schema": "tetra.v1.control-seal-raw-evidence-receipt.v2",
    "y2_encoding": "EXACT_CANONICAL_JSON_UTF8_NO_TRAILING_BYTES",
    "y2_tail": "ZERO",
    "header_layout": [
        {"offset": 0, "type": "u8[8]", "name": "magic:T4CSOUT1"},
        {"offset": 8, "type": "u32", "name": "abi:1"},
        {"offset": 12, "type": "u32", "name": "header_bytes:4096"},
        {"offset": 16, "type": "u64", "name": "total_bytes:3579904"},
        {"offset": 24, "type": "u64", "name": "raw_bundle_offset:4096"},
        {"offset": 32, "type": "u64", "name": "raw_bundle_bytes:3510272"},
        {"offset": 40, "type": "u64", "name": "y2_offset:3514368"},
        {"offset": 48, "type": "u64", "name": "y2_slot_bytes:65536"},
        {"offset": 56, "type": "u64", "name": "y2_logical_bytes"},
        {"offset": 64, "type": "u8[32]", "name": "capture_contract_sha256"},
        {"offset": 96, "type": "u8[32]", "name": "raw_bundle_sha256"},
        {"offset": 128, "type": "u8[32]", "name": "y2_sha256"},
        {"offset": 160, "type": "u8[32]", "name": "output_root_sha256"},
        {"offset": 192, "type": "u8[3904]", "name": "reserved_zero"},
    ],
    "raw_bundle_digest": "SHA256(EXACT_RAW_BUNDLE_BYTES)",
    "y2_digest": "SHA256(EXACT_CANONICAL_Y2_LOGICAL_BYTES)",
    "root_digest_domain": "tetra.control-seal.raw-output-envelope.v1\0",
    "root_digest_preimage": [
        "header_bytes[0:160]",
        "u8[32](0)",
        "header_bytes[192:4096]",
        "raw_bundle_bytes[0:3510272]",
        "y2_slot_bytes[0:65536]",
    ],
    "root_field_normalization": "ZERO_32_BYTES_AT_OFFSET_160",
    "component_order": ["HEADER", "RAW_BUNDLE", "Y2_SLOT"],
    "required_seals": [
        "F_SEAL_GROW",
        "F_SEAL_SHRINK",
        "F_SEAL_WRITE",
        "F_SEAL_SEAL",
    ],
    "seal_readback": "EXACT_REQUIRED_SET",
    "write_policy": (
        "PWRITE_EXACT_OFFSETS_NO_SHORT_WRITE_FSYNC_FSTAT_SEAL_READBACK"
    ),
}

EXECUTION_IDENTITY_PROFILE = {
    "name": "ControlSealExecutionIdentityClosureV1",
    "abi": 1,
    "contract_fd": 3,
    "validator_contract_fd": 4,
    "capture_producer_executable_fd": 19,
    "validator_executable_fd": 19,
    "executable_fd_kind": "SEALED_READ_ONLY_REGULAR_EXECVEAT_SOURCE",
    "executable_fd_materialization": (
        "COPY_EXACT_BYTES_TO_SEALABLE_MEMFD_VERIFY_SHA256_SEAL_REBIND_READ_ONLY"
    ),
    "executable_fd_required_seals": [
        "F_SEAL_GROW",
        "F_SEAL_SHRINK",
        "F_SEAL_WRITE",
        "F_SEAL_SEAL",
    ],
    "executable_launch": "EXECVEAT_FD19_EMPTY_PATH_AT_EMPTY_PATH",
    "executable_fd_preservation": "FD19_REMAINS_READ_ONLY_AFTER_EXECVEAT",
    "contract_encoding": "EXACT_CANONICAL_JSON_UTF8_NO_TRAILING_BYTES",
    "contract_identity": "SHA256_EXACT_CANONICAL_C8_BYTES",
    "attempt_binding_source": "C8_ATTEMPT_BINDING_SHA256",
    "execution_generation_source": "C8_EXECUTION_GENERATION_ID",
    "head_commit_source": "C8_HEAD_COMMIT_SHA256",
    "source_tree_source": "C8_SOURCE_TREE_SHA256",
    "dirty_policy": "FALSE_ONLY",
    "capture_producer_binding_source": (
        "SHA256_EXACT_CAPTURE_PRODUCER_EXECUTABLE_BYTES"
    ),
    "validator_executable_binding_source": (
        "SHA256_EXACT_VALIDATOR_EXECUTABLE_BYTES"
    ),
    "capture_producer_runtime_check": (
        "SHA256_EXACT_CURRENT_EXECUTABLE_BYTES_EQUALS_CAPTURE_PRODUCER_BINDING"
    ),
    "controller_runtime_check": (
        "SHA256_EXACT_CURRENT_EXECUTABLE_BYTES_EQUALS_CONTROLLER_ELF_SHA256"
    ),
    "validator_runtime_check": (
        "SHA256_EXACT_CURRENT_EXECUTABLE_BYTES_EQUALS_VALIDATOR_EXECUTABLE_BINDING"
    ),
    "launch_receipt_projection": (
        "ATTEMPT_GENERATION_HEAD_SOURCE_DIRTY_EXACT_EQUALITY"
    ),
    "raw_receipt_projection": (
        "ATTEMPT_GENERATION_HEAD_SOURCE_DIRTY_AND_CAPTURE_PRODUCER_EXACT_EQUALITY"
    ),
    "domain_verdict_projection": (
        "ATTEMPT_GENERATION_HEAD_SOURCE_DIRTY_AND_VALIDATOR_EXACT_EQUALITY"
    ),
    "path_fallback": "FORBIDDEN",
    "repository_discovery": "FORBIDDEN",
    "self_reported_identity": "FORBIDDEN",
    "compatibility_fallback": "FORBIDDEN",
}

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v74"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v74"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v74.json",
    "docs/contracts/release/v1-roadmap-task-io.v74.json",
    "docs/contracts/release/v1-external-capabilities.v73.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v73.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v74.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v74.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v76.json",
    "docs/contracts/release/v1-roadmap-coverage.v74.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v73.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v74.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v73.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v72.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v74-"
        "v1-042s-execution-identity-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v74.json",
    "docs/contracts/release/v1-authority-manifest.v74.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V73_POINTER,
    "scripts/release/v1_0/product_orchestration_v73.py",
    "scripts/release/v1_0/validate-v1-roadmap-v73.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v73_v1_042s_raw_output_envelope_"
        "successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v74.py",
    "scripts/release/v1_0/validate-v1-roadmap-v74.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v74_v1_042s_execution_identity_"
        "successor_test.py"
    ),
    DECISION_PATH,
    C7_PATH,
    C8_PATH,
    L4_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v74-transaction.json"


def _load_v73_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v73_for_v74", V73_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V73 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V73 = _load_v73_module()
_BASE = _V73._BASE
_PHASE_PROJECTION = _V73._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V73.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V73._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V73._load(root, relative)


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
        ("product-orchestration-v73", "product-orchestration-v74"),
        ("tetra.v1.roadmap.task-graph.v73", "tetra.v1.roadmap.task-graph.v74"),
        ("tetra.v1.roadmap.task-io.v73", "tetra.v1.roadmap.task-io.v74"),
        ("tetra.v1.external-capabilities.v72", "tetra.v1.external-capabilities.v73"),
        (
            "tetra.v1.roadmap.evidence-contracts.v72",
            "tetra.v1.roadmap.evidence-contracts.v73",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v73",
            "tetra.v1.roadmap.proof-registry.v74",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v73",
            "tetra.v1.roadmap.proof-case-manifest.v74",
        ),
        ("tetra.v1.roadmap.proof-cases.v73", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v75", "tetra.v1.invalidation-graph.v76"),
        ("tetra.v1.roadmap.coverage.v73", "tetra.v1.roadmap.coverage.v74"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v72",
            "tetra.v1.roadmap.local-output-contract-catalog.v73",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v73",
            "tetra.v1.roadmap-authority-registry.v74",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v72",
            "tetra.v1.roadmap.output-content-registry.v73",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v71",
            "tetra.v1.roadmap.generation-closure.v72",
        ),
        ("tetra.v1.authority-manifest.v73", "tetra.v1.authority-manifest.v74"),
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
    return _V73._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V73._descendants(nodes, edges, order, source)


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


def _repair_execution_identity(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    predecessor_marker = "E:" + PRIOR_SUCCESSOR_PATH
    new_markers = ["E:" + C8_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(predecessor_marker) != 1 or any(row in files for row in new_markers):
        raise ValidationFailure("V73 execution-identity source boundary drifted")
    insert_at = files.index(predecessor_marker) + 1
    files[insert_at:insert_at] = new_markers

    implementation = detail["implement"][2]
    if (
        implementation.count(OLD_CHAIN) != 1
        or implementation.count("before C7 consumes its SHA-256") != 1
        or implementation.count(
            "Use the exact C7 descriptor-only runtime-input and "
            "output-envelope closure."
        )
        != 1
        or IDENTITY_IMPLEMENTATION_CLAUSE in implementation
    ):
        raise ValidationFailure("V73 active C7 identity-boundary text drifted")
    detail["implement"][2] = implementation.replace(
        OLD_CHAIN, ACTIVE_CHAIN
    ).replace(
        "before C7 consumes its SHA-256", "before C8 consumes its SHA-256"
    ).replace(
        "Use the exact C7 descriptor-only runtime-input and output-envelope closure.",
        (
            "Use the exact C8 descriptor-only runtime-input, output-envelope "
            "and execution-identity closure."
        ),
    ) + IDENTITY_IMPLEMENTATION_CLAUSE

    old_done = detail["done"]
    new_done_suffix = (
        " ControlSealExecutionIdentityClosureV1 in C8 binds the exact attempt, "
        "generation, clean source identity, capture-producer executable and "
        "independent-validator executable. "
        "The producer, controller and validator each verify their exact current "
        "executable bytes at the descriptor-only boundary. L4, Y2 and V3 carry "
        "the same identity values without repository or pathname discovery."
    )
    if (
        old_done.count("C7/L4/S3/X3/Y2/V3") != 1
        or new_done_suffix in old_done
    ):
        raise ValidationFailure("V73 C7/L4 done claim drifted")
    detail["done"] = old_done.replace(
        "C7/L4/S3/X3/Y2/V3", "C8/L4/S3/X3/Y2/V3"
    ) + new_done_suffix
    old_forbidden = detail["forbidden"]
    if IDENTITY_NEGATIVE_CLAUSE in old_forbidden:
        raise ValidationFailure("V73 execution-identity negative contract drifted")
    detail["forbidden"] = old_forbidden + IDENTITY_NEGATIVE_CLAUSE
    if detail.get("residual_nonclaims") != [_V73._V72.RESIDUAL_NONCLAIM]:
        raise ValidationFailure("V73 residual nonclaim drifted")

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C8_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V73 already binds V74 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V73 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V73 task aggregate evidence requirement drifted")
    task["evidence_requirements"][-1] = detail["done"]

    _V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._regenerate_input_family(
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
        raise ValidationFailure("V73 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V73 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V73 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v74",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V73.load_generation(root)
    _V73.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v74"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v74",
        "task_io": "tetra.v1.roadmap.task-io.v74",
        "capabilities": "tetra.v1.external-capabilities.v73",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v73",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v74",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v74",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v73"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v74"}
        )
    _repair_execution_identity(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V74 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v76",
        "generation": "product-orchestration-v74",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "CONTROL_SEAL_EXECUTION_IDENTITY_CLOSURE_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": (
                "V1_042S_EXECUTION_IDENTITY_AND_EXECUTABLE_BINDINGS_UNSOURCED"
            ),
            "observed_failure_codes": [
                "V1_042S_C7_ATTEMPT_GENERATION_PROVENANCE_UNBOUND",
                "V1_042S_C7_CAPTURE_PRODUCER_EXECUTABLE_UNBOUND",
                "V1_042S_C7_CONTROLLER_RUNTIME_EXECUTABLE_UNBOUND",
                "V1_042S_C7_VALIDATOR_EXECUTABLE_UNBOUND",
                "V1_042S_C7_PATH_OR_REPOSITORY_DISCOVERY_FORBIDDEN",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_c8_attempt_generation_provenance",
                "control_seal_c8_clean_source_identity",
                "control_seal_c8_capture_producer_executable_binding",
                "control_seal_c8_controller_runtime_executable_binding",
                "control_seal_c8_validator_executable_binding",
                "control_seal_c8_l4_y2_v3_identity_projection",
                "control_seal_c8_no_path_or_repository_discovery",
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
        raise ValidationFailure("WK-EXE-02 V74 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V74 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V74 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V74 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V74 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V74 {key} digest closure drifted")

    predecessor = _V73.load_generation(root)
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
        raise ValidationFailure("V74 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 6:
        raise ValidationFailure("V74 V1-042S proof-case delta is not six")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V74 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V74 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v74"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V74 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V74 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V74 V1-023I command lost scoped registry")


def _validate_runtime_schema(root: Path) -> None:
    _V73._validate_runtime_schema(root)
    if hashlib.sha256((root / C7_PATH).read_bytes()).hexdigest() != C7_SHA256:
        raise ValidationFailure("immutable C7 predecessor drifted")

    c7 = _load(root, C7_PATH)
    c8 = _load(root, C8_PATH)
    c7_properties = c7.get("properties", {})
    properties = c8.get("properties", {})
    c7_required = set(c7.get("required", []))
    required = set(c8.get("required", []))
    additions = {
        *BOUND_IDENTITY_FIELDS,
        "dirty",
        "execution_identity_closure_profile",
    }
    permitted_changes = {
        "schema",
        "runtime_input_closure_profile",
        "producer_argv",
        "validator_argv",
    }
    retained_drift = [
        name
        for name, value in c7_properties.items()
        if name not in permitted_changes and properties.get(name) != value
    ]
    digest_schema = {"$ref": "roadmap-execution-kernel#/$defs/Sha256"}
    expected_closure = copy.deepcopy(
        c7_properties["runtime_input_closure_profile"]["const"]
    )
    expected_closure.update(
        {
            "name": "ControlSealRuntimeInputClosureV3",
            "descriptor_count": 15,
            "static_input_descriptor_count": 14,
            "last_fd": 19,
        }
    )
    expected_closure["rows"].append(
        {
            "fd": 19,
            "role": "CURRENT_EXECUTABLE",
            "kind": "SEALED_REGULAR",
            "access": "READ_ONLY_IMMUTABLE_EXECVEAT_SOURCE",
            "maximum_bytes_u64": "1073741824",
            "identity": (
                "SHA256_EXACT_BYTES_FSTAT_STABILITY_AND_EXACT_REQUIRED_SEALS"
            ),
            "required_seals": copy.deepcopy(
                EXECUTION_IDENTITY_PROFILE["executable_fd_required_seals"]
            ),
        }
    )
    if (
        c8.get("$schema") != c7.get("$schema")
        or c8.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v8"
        or c8.get("title")
        != (
            "Tetra v1 trace-isolated control-seal capture contract v8 with "
            "execution identity and executable provenance closure"
        )
        or c8.get("type") != "object"
        or c8.get("additionalProperties") is not False
        or c8.get("$defs") != c7.get("$defs")
        or required != set(properties)
        or required - c7_required != additions
        or set(properties) - set(c7_properties) != additions
        or retained_drift
        or properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v8"
        or any(properties.get(field) != digest_schema for field in BOUND_IDENTITY_FIELDS)
        or properties.get("dirty") != {"const": False}
        or properties.get("execution_identity_closure_profile", {}).get("const")
        != EXECUTION_IDENTITY_PROFILE
        or properties.get("runtime_input_closure_profile")
        != {"const": expected_closure}
        or properties.get("raw_evidence_output_envelope_profile")
        != c7_properties.get("raw_evidence_output_envelope_profile")
        or properties.get("raw_evidence_output_envelope_profile", {}).get("const")
        != RAW_OUTPUT_ENVELOPE_PROFILE
        or properties.get("producer_argv", {}).get("const") != PRODUCER_ARGV
        or properties.get("validator_argv", {}).get("const") != VALIDATOR_ARGV
        or PRODUCER_ARGV[-2:] != ["--current-executable-fd", "19"]
        or VALIDATOR_ARGV[-2:] != ["--current-executable-fd", "19"]
        or tuple(PRODUCER_ARGV[1::2]) != RUNTIME_INPUT_REQUIRED_OPTIONS
        or tuple(VALIDATOR_ARGV[1::2]) != VALIDATOR_REQUIRED_OPTIONS
    ):
        raise ValidationFailure("C8 execution-identity schema drifted")

    l4 = _load(root, L4_PATH)
    l4_properties = l4.get("properties", {})
    if (
        l4_properties.get("bootstrap_capability_table", {}).get("$ref")
        != (
            "control-seal-capture-contract.v6#/"
            "properties/bootstrap_capability_table"
        )
        or l4_properties.get("delegated_proc_fd_table", {}).get("$ref")
        != "control-seal-capture-contract.v6#/$defs/DelegatedProcFdTable"
        or properties.get("bootstrap_capability_table")
        != c7_properties.get("bootstrap_capability_table")
        or c8.get("$defs", {}).get("DelegatedProcFdTable")
        != c7.get("$defs", {}).get("DelegatedProcFdTable")
    ):
        raise ValidationFailure("C8 to immutable L4 structural projection drifted")

def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    _validate_runtime_schema(root)
    graph_ids = {
        task["id"]
        for task in generation["task_graph"]["tasks"]
        if any(
            "E:" + locator in task["authored_task_detail"]["files"]
            for locator in (C8_PATH, SUCCESSOR_PATH)
        )
    }
    io_ids = {
        task["task_id"]
        for task in generation["task_io"]["tasks"]
        if any(
            row["locator"] in {C8_PATH, SUCCESSOR_PATH}
            for row in task["paths"]
        )
    }
    if graph_ids != {TASK_ID} or io_ids != {TASK_ID}:
        raise ValidationFailure("V74 successor input task set is not exact")

    detail = _graph_task(generation["task_graph"], TASK_ID)[
        "authored_task_detail"
    ]
    implementation = detail["implement"][2]
    if (
        "E:" + L4_PATH not in detail["files"]
        or "E:" + PRIOR_SUCCESSOR_PATH not in detail["files"]
        or "E:" + C7_PATH not in detail["files"]
        or "E:" + C8_PATH not in detail["files"]
        or "E:" + SUCCESSOR_PATH not in detail["files"]
        or ACTIVE_CHAIN not in implementation
        or OLD_CHAIN in implementation
        or "before C7 consumes its SHA-256" in implementation
        or "before C8 consumes its SHA-256" not in implementation
        or (
            "Use the exact C7 descriptor-only runtime-input and "
            "output-envelope closure."
        )
        in implementation
        or (
            "Use the exact C8 descriptor-only runtime-input, output-envelope "
            "and execution-identity closure."
        )
        not in implementation
        or IDENTITY_IMPLEMENTATION_CLAUSE not in implementation
        or any(field not in implementation for field in BOUND_IDENTITY_FIELDS)
        or IDENTITY_NEGATIVE_CLAUSE not in detail["forbidden"]
        or "C8/L4/S3/X3/Y2/V3" not in detail["done"]
        or "ControlSealExecutionIdentityClosureV1" not in detail["done"]
        or detail["residual_nonclaims"] != [_V73._V72.RESIDUAL_NONCLAIM]
    ):
        raise ValidationFailure("V74 V1-042S authored identity closure drifted")

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (C8_PATH, SUCCESSOR_PATH):
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V74 task input drifted: {locator}")
    if (
        not task["negative_tests"]
        or task["negative_tests"][0] != detail["forbidden"]
    ):
        raise ValidationFailure("V74 task negative contract drifted")

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [
            row["locator"]
            for row in task["paths"]
            if row["access"] != "write"
        ],
        key=str.encode,
    )
    if any(
        row["input_locator_ids"] != read_inputs
        for row in proof["done_claims"]
    ):
        raise ValidationFailure("V74 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V74 proof/evidence text projection drifted")

def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V73_POINTER).read_bytes()).hexdigest() != V73_POINTER_SHA256:
        raise ValidationFailure("immutable Product V73 predecessor drift")
    if generation.get("generation") != "product-orchestration-v74":
        raise ValidationFailure("V74 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v74",
        "task_io": "tetra.v1.roadmap.task-io.v74",
        "capabilities": "tetra.v1.external-capabilities.v73",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v73",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v74",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v74",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v73",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V74 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v74":
            raise ValidationFailure(f"V74 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure("stale V73 authority locator remains: " + ", ".join(stale))
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._validate_repair(
            generation
        )
        _V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._validate_affected_tasks(
            generation
        )
        _V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(
            generation
        )
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v76"
        or invalidation.get("generation") != "product-orchestration-v74"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_EXECUTION_IDENTITY_CLOSURE_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_EXECUTION_IDENTITY_AND_EXECUTABLE_BINDINGS_UNSOURCED"
        or successor.get("observed_failure_codes")
        != [
            "V1_042S_C7_ATTEMPT_GENERATION_PROVENANCE_UNBOUND",
            "V1_042S_C7_CAPTURE_PRODUCER_EXECUTABLE_UNBOUND",
            "V1_042S_C7_CONTROLLER_RUNTIME_EXECUTABLE_UNBOUND",
            "V1_042S_C7_VALIDATOR_EXECUTABLE_UNBOUND",
            "V1_042S_C7_PATH_OR_REPOSITORY_DISCOVERY_FORBIDDEN",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("repaired_authority_locators") != list(OUTPUT_ORDER)
        or successor.get("repaired_contract_fields")
        != [
            "control_seal_c8_attempt_generation_provenance",
            "control_seal_c8_clean_source_identity",
            "control_seal_c8_capture_producer_executable_binding",
            "control_seal_c8_controller_runtime_executable_binding",
            "control_seal_c8_validator_executable_binding",
            "control_seal_c8_l4_y2_v3_identity_projection",
            "control_seal_c8_no_path_or_repository_discovery",
            "control_seal_proof_input_closure",
        ]
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V74 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V74 invalidated retained phase {retained}")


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
        "# Tetra v1 Product Orchestration V74 execution-identity repair\n\n"
        "V74 preserves immutable V73 and completed work outside the V1-042S "
        "descendant closure. C8 retains the complete C7 descriptor and raw-"
        "output protocols. It binds the attempt, generation, clean source "
        "identity, capture-producer executable and validator executable. The "
        "producer, controller and independent validator hash their exact current "
        "executable bytes at runtime. L4, Y2 and V3 carry the same bound identity "
        "without pathname fallback or repository discovery. C7, L4 and all "
        "prior manifests remain immutable historical inputs.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v74",
            "generation": "product-orchestration-v74",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v73",
            "generation": "product-orchestration-v74",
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
            "schema": "tetra.v1.roadmap.generation-closure.v72",
            "generation": "product-orchestration-v74",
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
        b"tetra-product-orchestration-v74\0"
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
            "schema": "tetra.v1.authority-manifest.v74",
            "manifest_version": 74,
            "generation": "product-orchestration-v74",
            "active": True,
            "predecessor": {
                "path": V73_POINTER,
                "sha256": V73_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V74 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V74 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V74 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V74 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V73._matches_output(path, expected)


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
                "authoritative V74 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V74 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v74-stage-", dir=root))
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
            raise ValidationFailure("published V74 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V74 execution-identity successor renderer"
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
        print(f"product-orchestration-v74: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
