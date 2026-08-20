#!/usr/bin/env python3
"""Publish V72 with signed V1-042S trace-authority attestation."""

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
    """The V72 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V71_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v71.py"
V71_POINTER = "docs/contracts/release/v1-authority-manifest.v71.json"
V71_POINTER_SHA256 = (
    "a01c1ffd657c34e1dbbbc7f67184055154745ecb91f64e61b88dc55a756c5ccd"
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
    "control_seal_trace_exchange_closure_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_trace_authority_attestation_successor_v1.md"
)
C5_PATH = "docs/contracts/release/control-seal-capture-contract.v5.schema.json"
C5_SHA256 = "c42e32bf4efe6407f16e3b901079aeb97fd57ec88a4be8d0fcef66148a7dc77d"
C6_PATH = "docs/contracts/release/control-seal-capture-contract.v6.schema.json"
L3_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v3.schema.json"
)
L3_SHA256 = "5c4602ef932243848971cda32b8e90fe1af5a6f0a00c399f96f8dd8c5c217bbe"
L4_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v4.schema.json"
)

OLD_CHAIN = "C5->L3->S3->X3->Y2->V3"
ACTIVE_CHAIN = "C6->L4->S3->X3->Y2->V3"
TRACE_IMPLEMENTATION_CLAUSE = (
    " Use the exact C6 contract-bound Ed25519 trace-authority key, kernel "
    "endpoint and L4 signed transcript closure. After the two ordered pidfd "
    "request-response exchanges, send the exact zero-right finalize record "
    "and require the exact signed authority attestation. Preserve all six "
    "packets, both endpoint observations, all kernel credentials, ancillary "
    "counts and both controller and provider monotonic boundaries. The "
    "independent validator must reconstruct every binary record, recompute "
    "the key, endpoint, request, response, exchange, finalize, attestation "
    "and attested-exchange digests, and verify the Ed25519 signature from L4 "
    "without fd4 or a producer verdict."
)
TRACE_NEGATIVE_CLAUSE = (
    " Do not accept C5/L3 unkeyed transcript consistency as provider "
    "authentication; omit, infer, duplicate, reorder or retry a pidfd request, "
    "response, finalize or attestation packet; accept a zero or changed key, "
    "key identifier, socket cookie, credential, ancillary count, monotonic "
    "boundary, finalize digest or attested root; accept a signature with the "
    "wrong key, domain, preimage or byte range; or let the validator trust "
    "controller-authored L4 fields instead of the signed binary attestation."
)
RESIDUAL_NONCLAIM = (
    "The checked-in call-site ELF and its policies are acceptance-runtime "
    "evidence only; a later same-commit live application capture, "
    "Kernel/root-compromise resistance, and external promotion remain later "
    "evidence claims."
)

PRODUCER_ARGV = [
    "tetra-control-seal-capture-v6",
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
    "tetra-control-seal-verify-v6",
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
TRACE_AUTHORITY_REQUIRED_FIELDS = (
    "endpoint_credential_source",
    "request_credential_source",
    "response_credential_source",
    "identity_digest_domain",
    "identity_digest_preimage",
    "socket_cookie_source",
    "request_role_values",
    "request_sequence_values",
    "request_digest_domain",
    "request_pair_digest_domain",
    "message_ancillary_profile",
    "request_response_binding",
    "exchange_digest_domain",
    "exchange_digest_preimage",
    "pidfd_request_count",
    "finalize_request_count",
    "finalize_request_record",
    "finalize_request_bytes",
    "finalize_request_rights_count",
    "finalize_request_credentials_cmsg_count",
    "attestation_response_count",
    "attestation_response_record",
    "attestation_response_bytes",
    "attestation_response_rights_count",
    "attestation_response_credentials_cmsg_count",
    "packet_count",
    "packet_order",
    "attestation_public_key",
    "attestation_key_id_domain",
    "attestation_key_id_preimage",
    "attestation_signature_algorithm",
    "attestation_signature_domain",
    "attestation_signature_preimage",
    "attestation_flag_meanings",
    "finalize_digest_domain",
    "attested_exchange_digest_domain",
    "attested_exchange_digest_preimage",
    "finalize_request_layout",
    "attestation_response_layout",
    "exchange_receipt",
)
L4_REQUIRED_FIELDS = (
    "trace_authority_public_key_ed25519_hex",
    "trace_authority_key_id_sha256",
    "trace_finalize_request_count",
    "trace_finalize_request_bytes",
    "trace_finalize_request_hex",
    "trace_finalize_request_sha256",
    "trace_finalize_request_credential_pid",
    "trace_finalize_request_credential_uid",
    "trace_finalize_request_credential_gid",
    "trace_finalize_request_sent_monotonic_ns_u64",
    "trace_authority_attestation_count",
    "trace_authority_attestation_bytes",
    "trace_authority_attestation_hex",
    "trace_authority_attestation_sha256",
    "trace_authority_signature_ed25519_hex",
    "trace_attestation_rights_count",
    "trace_attestation_credentials_cmsg_count",
    "trace_attestation_receive_flags",
    "trace_attestation_response_credential_pid",
    "trace_attestation_response_credential_uid",
    "trace_attestation_response_credential_gid",
    "provider_candidate_request_received_monotonic_ns_u64",
    "provider_candidate_response_sent_monotonic_ns_u64",
    "provider_worker_request_received_monotonic_ns_u64",
    "provider_worker_response_sent_monotonic_ns_u64",
    "trace_attestation_received_monotonic_ns_u64",
    "trace_attestation_retry_count",
    "trace_attested_exchange_order",
    "trace_attested_exchange_sha256",
)

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v72"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v72"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v72.json",
    "docs/contracts/release/v1-roadmap-task-io.v72.json",
    "docs/contracts/release/v1-external-capabilities.v71.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v71.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v72.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v72.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v74.json",
    "docs/contracts/release/v1-roadmap-coverage.v72.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v71.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v72.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v71.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v70.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v72-"
        "v1-042s-trace-authority-attestation-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v72.json",
    "docs/contracts/release/v1-authority-manifest.v72.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V71_POINTER,
    "scripts/release/v1_0/product_orchestration_v71.py",
    "scripts/release/v1_0/validate-v1-roadmap-v71.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v71_v1_042s_trace_exchange_closure_"
        "successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v72.py",
    "scripts/release/v1_0/validate-v1-roadmap-v72.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v72_v1_042s_trace_authority_attestation_"
        "successor_test.py"
    ),
    DECISION_PATH,
    C5_PATH,
    C6_PATH,
    L3_PATH,
    L4_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v72-transaction.json"


def _load_v71_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v71_for_v72", V71_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V71 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V71 = _load_v71_module()
_BASE = _V71._BASE
_PHASE_PROJECTION = _V71._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V71.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V71._json_bytes(value, canonical=canonical)


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V71._load(root, relative)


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
        ("product-orchestration-v71", "product-orchestration-v72"),
        ("tetra.v1.roadmap.task-graph.v71", "tetra.v1.roadmap.task-graph.v72"),
        ("tetra.v1.roadmap.task-io.v71", "tetra.v1.roadmap.task-io.v72"),
        ("tetra.v1.external-capabilities.v70", "tetra.v1.external-capabilities.v71"),
        (
            "tetra.v1.roadmap.evidence-contracts.v70",
            "tetra.v1.roadmap.evidence-contracts.v71",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v71",
            "tetra.v1.roadmap.proof-registry.v72",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v71",
            "tetra.v1.roadmap.proof-case-manifest.v72",
        ),
        ("tetra.v1.roadmap.proof-cases.v71", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v73", "tetra.v1.invalidation-graph.v74"),
        ("tetra.v1.roadmap.coverage.v71", "tetra.v1.roadmap.coverage.v72"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v70",
            "tetra.v1.roadmap.local-output-contract-catalog.v71",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v71",
            "tetra.v1.roadmap-authority-registry.v72",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v70",
            "tetra.v1.roadmap.output-content-registry.v71",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v69",
            "tetra.v1.roadmap.generation-closure.v70",
        ),
        ("tetra.v1.authority-manifest.v71", "tetra.v1.authority-manifest.v72"),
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
    return _V71._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V71._descendants(nodes, edges, order, source)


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


def _repair_trace_authority_attestation(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    predecessor_marker = "E:" + PRIOR_SUCCESSOR_PATH
    new_markers = ["E:" + C6_PATH, "E:" + L4_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(predecessor_marker) != 1 or any(row in files for row in new_markers):
        raise ValidationFailure("V71 trace-attestation successor source boundary drifted")
    insert_at = files.index(predecessor_marker) + 1
    files[insert_at:insert_at] = new_markers

    implementation = detail["implement"][2]
    if (
        implementation.count(OLD_CHAIN) != 1
        or implementation.count(_V71.TRACE_IMPLEMENTATION_CLAUSE) != 1
        or implementation.count("before C4 consumes its SHA-256") != 1
        or implementation.count(
            "Use the exact C4 descriptor-only runtime-input closure."
        )
        != 1
    ):
        raise ValidationFailure("V71 active C5/L3 implementation text drifted")
    detail["implement"][2] = implementation.replace(
        OLD_CHAIN, ACTIVE_CHAIN
    ).replace(
        _V71.TRACE_IMPLEMENTATION_CLAUSE, TRACE_IMPLEMENTATION_CLAUSE
    ).replace(
        "before C4 consumes its SHA-256", "before C6 consumes its SHA-256"
    ).replace(
        "Use the exact C4 descriptor-only runtime-input closure.",
        "Use the exact C6 descriptor-only runtime-input closure.",
    )

    old_done = detail["done"]
    old_done_suffix = (
        " The sealed L3 launch receipt preserves the exact trace-authority "
        "endpoint, request, response, credential, ancillary and time closure; "
        "the independent validator replays that closure from raw evidence."
    )
    new_done_suffix = (
        " The sealed L4 launch receipt preserves the exact finalize request "
        "and contract-bound Ed25519 authority attestation. The independent "
        "validator reconstructs every binary preimage and verifies the "
        "provider signature without fd4 or a producer verdict."
    )
    if (
        old_done.count("C5/L3/S3/X3/Y2/V3") != 1
        or old_done.count(old_done_suffix) != 1
    ):
        raise ValidationFailure("V71 C5/L3 done claim drifted")
    detail["done"] = old_done.replace(
        "C5/L3/S3/X3/Y2/V3", "C6/L4/S3/X3/Y2/V3"
    ).replace(old_done_suffix, new_done_suffix)
    old_forbidden = detail["forbidden"]
    if old_forbidden.count(_V71.TRACE_NEGATIVE_CLAUSE) != 1:
        raise ValidationFailure("V71 trace negative contract drifted")
    detail["forbidden"] = old_forbidden.replace(
        _V71.TRACE_NEGATIVE_CLAUSE, TRACE_NEGATIVE_CLAUSE
    )
    if detail.get("residual_nonclaims") != [RESIDUAL_NONCLAIM]:
        raise ValidationFailure("V71 residual nonclaim drifted")

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C6_PATH, L4_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V71 already binds V72 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V71 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V71 task aggregate evidence requirement drifted")
    task["evidence_requirements"][-1] = detail["done"]

    _V71._V70._V69._V68._V67._V66._V65._V64._V63._regenerate_input_family(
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
        raise ValidationFailure("V71 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V71 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V71 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v72",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V71.load_generation(root)
    _V71.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v72"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v72",
        "task_io": "tetra.v1.roadmap.task-io.v72",
        "capabilities": "tetra.v1.external-capabilities.v71",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v71",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v72",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v72",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v71"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v72"}
        )
    _repair_trace_authority_attestation(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V72 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v74",
        "generation": "product-orchestration-v72",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": (
                "CONTROL_SEAL_TRACE_AUTHORITY_ATTESTATION_SUCCESSOR_V1"
            ),
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": (
                "V1_042S_TRACE_AUTHORITY_PROVIDER_ATTESTATION_MISSING"
            ),
            "observed_failure_codes": [
                "V1_042S_V71_UNKEYED_TRANSCRIPT_CONTROLLER_FORGEABLE",
                "V1_042S_TRACE_RECEIPT_SELF_HASH_UNAUTHENTICATED",
                "V1_042S_L3_PROVIDER_STATEMENT_ABSENT",
                "V1_042S_V3_FD4_OR_SIGNATURE_AUTHENTICATOR_ABSENT",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_c6_trace_authority_ed25519_key",
                "control_seal_c6_trace_exchange_finalize_record",
                "control_seal_c6_signed_authority_attestation",
                "control_seal_l4_provider_authenticated_transcript",
                "control_seal_v3_offline_signature_replay",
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
        raise ValidationFailure("WK-EXE-02 V72 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(f"{task['task_id']} V72 mutation authority is stale")
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V72 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V72 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V72 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V72 {key} digest closure drifted")

    predecessor = _V71.load_generation(root)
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
    if input_delta != 3 or output_delta != 0:
        raise ValidationFailure("V72 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 9:
        raise ValidationFailure("V72 V1-042S proof-case delta is not nine")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V72 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V72 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v72"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V72 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V72 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V72 V1-023I command lost scoped registry")


def _validate_runtime_schema(root: Path) -> None:
    if hashlib.sha256((root / C5_PATH).read_bytes()).hexdigest() != C5_SHA256:
        raise ValidationFailure("immutable C5 predecessor drifted")
    if hashlib.sha256((root / L3_PATH).read_bytes()).hexdigest() != L3_SHA256:
        raise ValidationFailure("immutable L3 predecessor drifted")

    c5 = _load(root, C5_PATH)
    c6 = _load(root, C6_PATH)
    properties = c6.get("properties", {})
    required = set(c6.get("required", []))
    c5_properties = c5.get("properties", {})
    c5_required = set(c5.get("required", []))
    added_contract_fields = {
        "trace_authority_public_key_ed25519_hex",
        "trace_authority_key_id_sha256",
    }
    permitted_changes = {
        "schema",
        "trace_authority_channel_profile",
        "runtime_input_closure_profile",
        "producer_argv",
        "validator_argv",
    }
    retained_drift = [
        name
        for name, value in c5_properties.items()
        if name not in permitted_changes and properties.get(name) != value
    ]
    digest_fields = {
        "trace_authority_identity_sha256",
        "trace_authority_key_id_sha256",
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
    trace = properties.get("trace_authority_channel_profile", {}).get("const", {})
    closure = properties.get("runtime_input_closure_profile", {}).get("const", {})
    rows = closure.get("rows", [])
    expected_closure = copy.deepcopy(
        c5_properties["runtime_input_closure_profile"]["const"]
    )
    endpoint_row = next(row for row in expected_closure["rows"] if row["fd"] == 4)
    endpoint_row["identity"] = (
        "CONTRACT_BOUND_ED25519_KEY_KERNEL_UCRED_SO_COOKIE_AND_SIGNED_EXCHANGE"
    )
    expected_packet_order = [
        "CANDIDATE_REQUEST",
        "CANDIDATE_RESPONSE",
        "WORKER_REQUEST",
        "WORKER_RESPONSE",
        "EXCHANGE_FINALIZE_REQUEST",
        "AUTHORITY_ATTESTATION_RESPONSE",
    ]
    expected_trace_required_fields = (
        "endpoint_credential_source",
        "request_credential_source",
        "response_credential_source",
        "identity_digest_domain",
        "identity_digest_preimage",
        "socket_cookie_source",
        "request_role_values",
        "request_sequence_values",
        "request_digest_domain",
        "request_pair_digest_domain",
        "message_ancillary_profile",
        "request_response_binding",
        "exchange_digest_domain",
        "exchange_digest_preimage",
        "pidfd_request_count",
        "finalize_request_count",
        "finalize_request_record",
        "finalize_request_bytes",
        "finalize_request_rights_count",
        "finalize_request_credentials_cmsg_count",
        "attestation_response_count",
        "attestation_response_record",
        "attestation_response_bytes",
        "attestation_response_rights_count",
        "attestation_response_credentials_cmsg_count",
        "packet_count",
        "packet_order",
        "attestation_public_key",
        "attestation_key_id_domain",
        "attestation_key_id_preimage",
        "attestation_signature_algorithm",
        "attestation_signature_domain",
        "attestation_signature_preimage",
        "attestation_flag_meanings",
        "finalize_digest_domain",
        "attested_exchange_digest_domain",
        "attested_exchange_digest_preimage",
        "finalize_request_layout",
        "attestation_response_layout",
        "exchange_receipt",
    )
    expected_ancillary = [
        {
            "packet": "CANDIDATE_REQUEST",
            "rights_count": 1,
            "right_role": "PIDFD",
            "credentials_cmsg_count": 1,
            "receive_flags": "MSG_CMSG_CLOEXEC",
            "truncation": "FORBIDDEN",
        },
        {
            "packet": "CANDIDATE_RESPONSE",
            "rights_count": 0,
            "right_role": "NONE",
            "credentials_cmsg_count": 1,
            "receive_flags": "MSG_CMSG_CLOEXEC",
            "truncation": "FORBIDDEN",
        },
        {
            "packet": "WORKER_REQUEST",
            "rights_count": 1,
            "right_role": "PIDFD",
            "credentials_cmsg_count": 1,
            "receive_flags": "MSG_CMSG_CLOEXEC",
            "truncation": "FORBIDDEN",
        },
        {
            "packet": "WORKER_RESPONSE",
            "rights_count": 0,
            "right_role": "NONE",
            "credentials_cmsg_count": 1,
            "receive_flags": "MSG_CMSG_CLOEXEC",
            "truncation": "FORBIDDEN",
        },
        {
            "packet": "EXCHANGE_FINALIZE_REQUEST",
            "rights_count": 0,
            "right_role": "NONE",
            "credentials_cmsg_count": 1,
            "receive_flags": "MSG_CMSG_CLOEXEC",
            "truncation": "FORBIDDEN",
        },
        {
            "packet": "AUTHORITY_ATTESTATION_RESPONSE",
            "rights_count": 0,
            "right_role": "NONE",
            "credentials_cmsg_count": 1,
            "receive_flags": "MSG_CMSG_CLOEXEC",
            "truncation": "FORBIDDEN",
        },
    ]
    expected_finalize_offsets = [
        (0, "u8[8]"),
        (8, "u32"),
        (12, "u32"),
        (16, "u8[32]"),
        (48, "u8[32]"),
        (80, "u8[32]"),
        (112, "u64"),
        (120, "u64"),
        (128, "u64"),
        (136, "u64"),
        (144, "u32[4]"),
        (160, "u32[4]"),
        (176, "u8[32]"),
        (208, "u8[32]"),
        (240, "u8[16]"),
    ]
    expected_finalize_names = [
        "magic:T4CSTFN1",
        "abi",
        "bytes",
        "capture_contract_sha256",
        "trace_exchange_sha256",
        "trace_authority_identity_sha256",
        "candidate_request_sent_ns",
        "candidate_response_received_ns",
        "worker_request_sent_ns",
        "worker_response_received_ns",
        "candidate_response_credential_pid_uid_gid_zero",
        "worker_response_credential_pid_uid_gid_zero",
        "candidate_response_sha256",
        "worker_response_sha256",
        "reserved_zero",
    ]
    expected_attestation_offsets = [
        (0, "u8[16]"),
        (16, "u32"),
        (20, "u32"),
        (24, "u32"),
        (28, "u32"),
        (32, "u8[32]"),
        (64, "u8[32]"),
        (96, "u8[32]"),
        (128, "u8[32]"),
        (160, "u8[32]"),
        (192, "u8[32]"),
        (224, "u8[32]"),
        (256, "u8[32]"),
        (288, "u8[32]"),
        (320, "u8[32]"),
        (352, "u8[32]"),
        (384, "u32[4]"),
        (400, "u32[4]"),
        (416, "u64"),
        (424, "u64"),
        (432, "u64"),
        (440, "u64"),
        (448, "u8[64]"),
    ]
    expected_attestation_names = [
        "magic:T4CSTRACEAUTHV1\0",
        "bytes",
        "abi",
        "flags:31",
        "pidfd_request_count:2",
        "capture_contract_sha256",
        "trace_authority_identity_sha256",
        "trace_authority_key_id_sha256",
        "trace_request_pair_sha256",
        "trace_receipt_pair_sha256",
        "trace_exchange_sha256",
        "trace_finalize_request_sha256",
        "candidate_request_sha256",
        "worker_request_sha256",
        "candidate_response_sha256",
        "worker_response_sha256",
        "candidate_request_credential_pid_uid_gid_cmsg_count",
        "worker_request_credential_pid_uid_gid_cmsg_count",
        "candidate_request_received_ns",
        "candidate_response_sent_ns",
        "worker_request_received_ns",
        "worker_response_sent_ns",
        "ed25519_signature",
    ]
    if (
        c6.get("additionalProperties") is not False
        or properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v6"
        or required != set(properties)
        or required - c5_required != added_contract_fields
        or set(properties) - set(c5_properties) != added_contract_fields
        or retained_drift
        or not digest_fields.issubset(required)
        or any(
            properties.get(name, {}).get("$ref")
            != "roadmap-execution-kernel#/$defs/Sha256"
            for name in digest_fields
        )
        or properties.get("trace_authority_public_key_ed25519_hex")
        != {
            "type": "string",
            "pattern": "^[0-9a-f]{64}$",
            "not": {"const": "0000000000000000000000000000000000000000000000000000000000000000"},
        }
        or properties.get("producer_argv", {}).get("const") != PRODUCER_ARGV
        or properties.get("validator_argv", {}).get("const") != VALIDATOR_ARGV
        or tuple(PRODUCER_ARGV[1::2]) != RUNTIME_INPUT_REQUIRED_OPTIONS
        or tuple(VALIDATOR_ARGV[1::2]) != VALIDATOR_REQUIRED_OPTIONS
        or closure != expected_closure
        or closure.get("descriptor_count") != 14
        or closure.get("static_input_descriptor_count") != 13
        or [row.get("fd") for row in rows] != list(range(4, 18))
        or trace.get("name") != "ControlSealTraceAuthorityChannelV2"
        or trace.get("fd") != 4
        or trace.get("transport")
        != "AF_UNIX_SOCK_SEQPACKET_CLOEXEC_PASSCRED_SCM_RIGHTS"
        or trace.get("request_count") != 2
        or trace.get("response_count") != 2
        or trace.get("pidfd_request_count") != 2
        or trace.get("finalize_request_count") != 1
        or trace.get("finalize_request_record")
        != "TetraTraceExchangeFinalizeV1"
        or trace.get("finalize_request_bytes") != 256
        or trace.get("finalize_request_rights_count") != 0
        or trace.get("finalize_request_credentials_cmsg_count") != 1
        or trace.get("attestation_response_count") != 1
        or trace.get("attestation_response_record")
        != "TetraTraceAuthorityAttestationV1"
        or trace.get("attestation_response_bytes") != 512
        or trace.get("attestation_response_rights_count") != 0
        or trace.get("attestation_response_credentials_cmsg_count") != 1
        or trace.get("packet_count") != 6
        or trace.get("packet_order") != expected_packet_order
        or trace.get("provider_authentication")
        != "CONTRACT_BOUND_ED25519_TRANSCRIPT_AUTHORITY_AND_KERNEL_ENDPOINT"
        or trace.get("attestation_public_key")
        != "trace_authority_public_key_ed25519_hex"
        or trace.get("attestation_key_id_domain")
        != "tetra.control-seal.trace-authority-key.v1\0"
        or trace.get("attestation_key_id_preimage")
        != ["ed25519_public_key_32"]
        or trace.get("attestation_signature_algorithm") != "Ed25519"
        or trace.get("attestation_signature_domain")
        != "tetra.control-seal.trace-authority-attestation.v1\0"
        or trace.get("attestation_signature_preimage")
        != ["TetraTraceAuthorityAttestationV1.bytes[0:448]"]
        or trace.get("attestation_flag_meanings")
        != {
            "bit0": "CANDIDATE_REQUEST_RIGHT_CREDENTIAL_FLAGS_EXACT",
            "bit1": "WORKER_REQUEST_RIGHT_CREDENTIAL_FLAGS_EXACT",
            "bit2": (
                "FINALIZE_REQUEST_ZERO_RIGHT_CONTROLLER_CREDENTIAL_FLAGS_EXACT"
            ),
            "bit3": "BOTH_RESPONSES_SENT_BEFORE_BOUND_FINALIZE",
            "bit4": "ZERO_RETRY_AND_PROVIDER_MONOTONIC_ORDER_EXACT",
        }
        or trace.get("identity_digest_domain")
        != "tetra.control-seal.trace-authority-endpoint.v2\0"
        or trace.get("identity_digest_preimage")
        != [
            "trace_authority_key_id_sha256",
            "u32le(peer_pid)",
            "u32le(peer_uid)",
            "u32le(peer_gid)",
            "u32le(0)",
            "u64le(SO_COOKIE)",
        ]
        or trace.get("finalize_digest_domain")
        != "tetra.control-seal.trace-finalize.v1\0"
        or trace.get("attested_exchange_digest_domain")
        != "tetra.control-seal.trace-attested-exchange.v1\0"
        or trace.get("attested_exchange_digest_preimage")
        != [
            "trace_exchange_sha256",
            "trace_finalize_request_sha256",
            "trace_authority_attestation_sha256",
        ]
        or trace.get("message_ancillary_profile") != expected_ancillary
        or trace.get("request_response_binding")
        != [
            "RESPONSE_ATTEMPT_EQUALS_REQUEST_ATTEMPT",
            "RESPONSE_PROCESS_IDENTITY_EQUALS_REQUEST_PIDFD_IDENTITY",
            "BOTH_REQUEST_CREDENTIALS_EQUAL_CONTROLLER_CREDENTIAL",
            "BOTH_RESPONSE_CREDENTIALS_EQUAL_ENDPOINT_PEER_CREDENTIAL",
            "RESPONSE_FOLLOWS_BOUND_REQUEST",
            "FINALIZE_BINDS_CONTROLLER_OBSERVED_EXCHANGE",
            "ATTESTATION_SIGNS_FINALIZE_AND_PROVIDER_REQUEST_OBSERVATIONS",
            "ED25519_SIGNATURE_VERIFIES_UNDER_CONTRACT_KEY",
        ]
        or trace.get("exchange_receipt")
        != "ControlSealEvidenceLaunchReceiptV4"
        or TRACE_AUTHORITY_REQUIRED_FIELDS != expected_trace_required_fields
        or set(expected_trace_required_fields) - set(trace)
        or [
            (row.get("offset"), row.get("type"), row.get("name"))
            for row in trace.get("finalize_request_layout", [])
        ]
        != [
            (*layout, name)
            for layout, name in zip(
                expected_finalize_offsets, expected_finalize_names, strict=True
            )
        ]
        or [
            (row.get("offset"), row.get("type"), row.get("name"))
            for row in trace.get("attestation_response_layout", [])
        ]
        != [
            (*layout, name)
            for layout, name in zip(
                expected_attestation_offsets,
                expected_attestation_names,
                strict=True,
            )
        ]
    ):
        raise ValidationFailure("C6 signed trace-authority schema drifted")

    l3 = _load(root, L3_PATH)
    l4 = _load(root, L4_PATH)
    l3_properties = l3.get("properties", {})
    l4_properties = l4.get("properties", {})
    l3_required = set(l3.get("required", []))
    l4_required = set(l4.get("required", []))
    permitted_l4_changes = {
        "schema",
        "bootstrap_capability_table",
        "delegated_proc_fd_table",
    }
    retained_l4_drift = [
        name
        for name, value in l3_properties.items()
        if name not in permitted_l4_changes and l4_properties.get(name) != value
    ]
    nonzero_u64 = {
        "allOf": [
            {"$ref": "roadmap-execution-kernel#/$defs/SemanticU64"},
            {"not": {"const": "0"}},
        ]
    }
    pid = {"type": "integer", "minimum": 1, "maximum": 4294967295}
    uid_gid = {"type": "integer", "minimum": 0, "maximum": 4294967295}
    nonzero_time_fields = {
        "trace_finalize_request_sent_monotonic_ns_u64",
        "provider_candidate_request_received_monotonic_ns_u64",
        "provider_candidate_response_sent_monotonic_ns_u64",
        "provider_worker_request_received_monotonic_ns_u64",
        "provider_worker_response_sent_monotonic_ns_u64",
        "trace_attestation_received_monotonic_ns_u64",
    }
    digest_l4_fields = {
        "trace_authority_key_id_sha256",
        "trace_finalize_request_sha256",
        "trace_authority_attestation_sha256",
        "trace_attested_exchange_sha256",
    }
    if (
        l4.get("additionalProperties") is not False
        or l4_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-evidence-launch-receipt.v4"
        or l4_required != set(l4_properties)
        or l4_required - l3_required != set(L4_REQUIRED_FIELDS)
        or set(l4_properties) - set(l3_properties) != set(L4_REQUIRED_FIELDS)
        or retained_l4_drift
        or l4_properties.get("bootstrap_capability_table", {}).get("$ref")
        != "control-seal-capture-contract.v6#/properties/bootstrap_capability_table"
        or l4_properties.get("delegated_proc_fd_table", {}).get("$ref")
        != "control-seal-capture-contract.v6#/$defs/DelegatedProcFdTable"
        or l4_properties.get("trace_authority_public_key_ed25519_hex")
        != {
            "type": "string",
            "pattern": "^[0-9a-f]{64}$",
            "not": {"const": "0000000000000000000000000000000000000000000000000000000000000000"},
        }
        or l4_properties.get("trace_authority_signature_ed25519_hex")
        != {
            "type": "string",
            "pattern": "^[0-9a-f]{128}$",
            "not": {"const": "00000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000000"},
        }
        or l4_properties.get("trace_finalize_request_count", {}).get("const") != 1
        or l4_properties.get("trace_finalize_request_bytes", {}).get("const")
        != 256
        or l4_properties.get("trace_finalize_request_hex", {}).get("pattern")
        != "^[0-9a-f]{512}$"
        or l4_properties.get("trace_authority_attestation_count", {}).get("const")
        != 1
        or l4_properties.get("trace_authority_attestation_bytes", {}).get("const")
        != 512
        or l4_properties.get("trace_authority_attestation_hex", {}).get("pattern")
        != "^[0-9a-f]{1024}$"
        or l4_properties.get("trace_attestation_rights_count", {}).get("const")
        != 0
        or l4_properties.get(
            "trace_attestation_credentials_cmsg_count", {}
        ).get("const")
        != 1
        or l4_properties.get("trace_attestation_receive_flags", {}).get("const")
        != "MSG_CMSG_CLOEXEC"
        or l4_properties.get("trace_attestation_retry_count", {}).get("const")
        != 0
        or l4_properties.get("trace_attested_exchange_order", {}).get("const")
        != expected_packet_order
        or any(l4_properties.get(name) != nonzero_u64 for name in nonzero_time_fields)
        or any(
            l4_properties.get(name, {}).get("$ref")
            != "roadmap-execution-kernel#/$defs/Sha256"
            for name in digest_l4_fields
        )
        or l4_properties.get("trace_finalize_request_credential_pid") != pid
        or l4_properties.get("trace_attestation_response_credential_pid") != pid
        or any(
            l4_properties.get(name) != uid_gid
            for name in (
                "trace_finalize_request_credential_uid",
                "trace_finalize_request_credential_gid",
                "trace_attestation_response_credential_uid",
                "trace_attestation_response_credential_gid",
            )
        )
    ):
        raise ValidationFailure("L4 signed trace-authority receipt schema drifted")


def _validate_successor_contract(root: Path, generation: dict[str, Any]) -> None:
    _validate_runtime_schema(root)
    graph_ids = {
        task["id"]
        for task in generation["task_graph"]["tasks"]
        if any(
            "E:" + locator in task["authored_task_detail"]["files"]
            for locator in (C6_PATH, L4_PATH, SUCCESSOR_PATH)
        )
    }
    io_ids = {
        task["task_id"]
        for task in generation["task_io"]["tasks"]
        if any(
            row["locator"] in {SUCCESSOR_PATH, C6_PATH, L4_PATH}
            for row in task["paths"]
        )
    }
    if graph_ids != {TASK_ID} or io_ids != {TASK_ID}:
        raise ValidationFailure("V72 successor input task set is not exact")
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    if (
        "E:" + C5_PATH not in detail["files"]
        or "E:" + L3_PATH not in detail["files"]
        or "E:" + PRIOR_SUCCESSOR_PATH not in detail["files"]
        or "E:" + C6_PATH not in detail["files"]
        or "E:" + L4_PATH not in detail["files"]
        or "E:" + SUCCESSOR_PATH not in detail["files"]
        or ACTIVE_CHAIN not in detail["implement"][2]
        or OLD_CHAIN in detail["implement"][2]
        or "before C4 consumes its SHA-256" in detail["implement"][2]
        or "Use the exact C4 descriptor-only runtime-input closure."
        in detail["implement"][2]
        or "before C6 consumes its SHA-256" not in detail["implement"][2]
        or "Use the exact C6 descriptor-only runtime-input closure."
        not in detail["implement"][2]
        or _V71.TRACE_IMPLEMENTATION_CLAUSE in detail["implement"][2]
        or TRACE_IMPLEMENTATION_CLAUSE not in detail["implement"][2]
        or _V71.TRACE_NEGATIVE_CLAUSE in detail["forbidden"]
        or TRACE_NEGATIVE_CLAUSE not in detail["forbidden"]
        or detail["residual_nonclaims"] != [RESIDUAL_NONCLAIM]
    ):
        raise ValidationFailure("V72 V1-042S authored runtime closure drifted")
    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in (C6_PATH, L4_PATH, SUCCESSOR_PATH):
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V72 task input drifted: {locator}")
    if not task["negative_tests"] or task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V72 task negative contract drifted")
    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V72 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V72 proof/evidence text projection drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V71_POINTER).read_bytes()).hexdigest() != V71_POINTER_SHA256:
        raise ValidationFailure("immutable Product V71 predecessor drift")
    if generation.get("generation") != "product-orchestration-v72":
        raise ValidationFailure("V72 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v72",
        "task_io": "tetra.v1.roadmap.task-io.v72",
        "capabilities": "tetra.v1.external-capabilities.v71",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v71",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v72",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v72",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v71",
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V72 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v72":
            raise ValidationFailure(f"V72 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure("stale V71 authority locator remains: " + ", ".join(stale))
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V71._V70._V69._V68._V67._V66._V65._V64._validate_repair(
            generation
        )
        _V71._V70._V69._V68._V67._V66._V65._V64._V63._validate_affected_tasks(
            generation
        )
        _V71._V70._V69._V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(
            generation
        )
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v74"
        or invalidation.get("generation") != "product-orchestration-v72"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_TRACE_AUTHORITY_ATTESTATION_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_TRACE_AUTHORITY_PROVIDER_ATTESTATION_MISSING"
        or successor.get("observed_failure_codes")
        != [
            "V1_042S_V71_UNKEYED_TRANSCRIPT_CONTROLLER_FORGEABLE",
            "V1_042S_TRACE_RECEIPT_SELF_HASH_UNAUTHENTICATED",
            "V1_042S_L3_PROVIDER_STATEMENT_ABSENT",
            "V1_042S_V3_FD4_OR_SIGNATURE_AUTHENTICATOR_ABSENT",
        ]
        or successor.get("mismatched_task_ids") != [TASK_ID]
        or successor.get("decision_successor_path") != SUCCESSOR_PATH
        or successor.get("repaired_authority_locators") != list(OUTPUT_ORDER)
        or successor.get("repaired_contract_fields")
        != [
            "control_seal_c6_trace_authority_ed25519_key",
            "control_seal_c6_trace_exchange_finalize_record",
            "control_seal_c6_signed_authority_attestation",
            "control_seal_l4_provider_authenticated_transcript",
            "control_seal_v3_offline_signature_replay",
            "control_seal_proof_input_closure",
        ]
        or successor.get("invalidated_phase_ids") != descendants
        or successor.get("invalidated_phase_count") != len(descendants)
        or successor.get("prior_bootstrap_trust_reusable") is not True
        or successor.get("prior_product_implementation_reusable_outside_invalidation")
        is not True
        or successor.get("prior_product_evidence_reusable") is not False
    ):
        raise ValidationFailure("V72 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V72 invalidated retained phase {retained}")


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
        "# Tetra v1 Product Orchestration V72 trace-authority attestation repair\n\n"
        "V72 preserves immutable V71 and completed work outside the V1-042S "
        "descendant closure. C6 keeps protocol ABI 3 and the descriptor-only "
        "runtime inputs. It binds fd4 to an exact kernel endpoint and one "
        "contract Ed25519 key. After the two pidfd exchanges, a finalize "
        "request causes the provider to sign the exact transcript and its "
        "request-side kernel observations. L4 preserves that signature so the "
        "independent validator can authenticate the provider without fd4 or a "
        "producer verdict. C5, L3 and all prior manifests remain immutable "
        "historical inputs.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v72",
            "generation": "product-orchestration-v72",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v71",
            "generation": "product-orchestration-v72",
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
            "schema": "tetra.v1.roadmap.generation-closure.v70",
            "generation": "product-orchestration-v72",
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
        b"tetra-product-orchestration-v72\0"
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
            "schema": "tetra.v1.authority-manifest.v72",
            "manifest_version": 72,
            "generation": "product-orchestration-v72",
            "active": True,
            "predecessor": {
                "path": V71_POINTER,
                "sha256": V71_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V72 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V72 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V72 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V72 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V71._matches_output(path, expected)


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
                "authoritative V72 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V72 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v72-stage-", dir=root))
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
            raise ValidationFailure("published V72 member differs: " + ", ".join(stale))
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
        description="Product Orchestration V72 control-seal successor renderer"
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
        print(f"product-orchestration-v72: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
