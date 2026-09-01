#!/usr/bin/env python3
"""Publish V76 with the causally valid V1-042S bootstrap reservation."""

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
    """The V76 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V75_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v75.py"
V75_POINTER = "docs/contracts/release/v1-authority-manifest.v75.json"
V75_POINTER_SHA256 = (
    "e7c48fb7d72660dedcd85c22dabc5aa21183fdcdf78865398579aae17db7504d"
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
    "control_seal_pre_trace_launch_context_successor_v1.md"
)
SUCCESSOR_PATH = (
    "docs/architecture/"
    "control_seal_bootstrap_reservation_successor_v1.md"
)
C9_PATH = "docs/contracts/release/control-seal-capture-contract.v9.schema.json"
C9_SHA256 = "4c0a860948722909315b5cce79677be6323288080e93447a2080d53030f9ca52"
C10_PATH = "docs/contracts/release/control-seal-capture-contract.v10.schema.json"
L5_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v5.schema.json"
)
L5_SHA256 = "468e2255320e029b7dd537129481c0f85a2472fb98f34dd0ed7b3eaf7c16fe36"
L6_PATH = (
    "docs/contracts/release/control-seal-evidence-launch-receipt.v6.schema.json"
)

OLD_CHAIN = "C9->L5->S3->X3->Y2->V3"
ACTIVE_CHAIN = "C10->L6->S3->X3->Y2->V3"
RESERVATION_PROFILE = {
    "domain": "tetra.control-seal.bootstrap-adopted-subset.v1\0",
    "preimage": [
        "DOMAIN",
        "ENVELOPE_SHA32",
        "ENDPOINT_ROLE_U32LE",
        "FIRST_ORDINAL_U32LE",
        "COUNT_U32LE",
        "EXACT_CONTIGUOUS_ROWS",
        "ENDPOINT_EXTENSION64",
    ],
    "candidate_extension": (
        "PRIVATE_SINK_RESERVATION_SHA32||CANDIDATE_FD3_BINDING32"
    ),
    "worker_extension": "ZERO32||WORKER_FD3_BINDING32",
    "reservation_domain": (
        "tetra.control-seal.candidate-private-sink-reservation.v2\0"
    ),
    "reservation_preimage": [
        "DOMAIN",
        "ATTEMPT32",
        "GENERATION32",
        "FD_199_U32LE",
        "PRE_PREPARE_EBADF_I32LE",
        "PRE_PREPARE_FCNTL_CALLSITE_SHA32",
    ],
    "reservation_completion": "BEFORE_CANDIDATE_PREPARE_ACK",
    "adoption_domain": (
        "tetra.control-seal.candidate-receipt-sink-adoption.v1\0"
    ),
    "adoption_preimage": [
        "DOMAIN",
        "ATTEMPT32",
        "GENERATION32",
        "PRIVATE_SINK_RESERVATION_SHA32",
        "BOOTSTRAP_COMMIT_SHA32",
        "SINK_OBJECT_ID32",
        "RECEIPT_SEAL_READBACK_SHA32",
        "C5_R2_PROGRAM_SHA32",
        "PRE_DUP3_FCNTL_CALLSITE_SHA32",
        "DUP3_198_TO_199_CALLSITE_SHA32",
        "CLOSE_198_CALLSITE_SHA32",
        "SOURCE_FD_198_U32LE",
        "TARGET_FD_199_U32LE",
        "EXPECTED_EBADF_I32LE",
    ],
    "adoption_completion": "AFTER_CONTROLLER_RO_RECEIPT_SEAL_READBACK",
    "adoption_proof_source": (
        "EXACT_C5_R2_CONTROL_FLOW_PLUS_CONTROLLER_RO_RECEIPT_SEAL_READBACK"
    ),
    "future_observation_in_prepare_digest": "FORBIDDEN",
    "use_before_commit": "FORBIDDEN",
}

L6_REPLAY_PROFILE = {
    "name": "ControlSealBootstrapReservationReplayV1",
    "abi": 1,
    "prepare_digest_field": "candidate_private_sink_reservation_sha256",
    "prepare_digest_profile": "CandidatePrivateSinkReservationV2",
    "prepare_boundary": "BEFORE_CANDIDATE_PREPARE_ACK",
    "prepare_observation": "PRE_PREPARE_FD199_EBADF_ONLY",
    "post_commit_digest_field": "candidate_receipt_sink_adoption_sha256",
    "post_commit_digest_profile": "CandidateReceiptSinkAdoptionV1",
    "post_commit_boundary": "AFTER_CONTROLLER_RO_RECEIPT_SEAL_READBACK",
    "post_commit_proof_source": (
        "EXACT_C5_R2_CONTROL_FLOW_PLUS_CONTROLLER_RO_RECEIPT_SEAL_READBACK"
    ),
    "causal_order": [
        "PRE_PREPARE_FD199_EBADF",
        "CANDIDATE_PREPARE_ACK",
        "WORKER_PREPARE_ACK",
        "CANDIDATE_COMMIT",
        "WORKER_COMMIT",
        "PRE_DUP3_FD199_EBADF",
        "DUP3_198_TO_199_O_CLOEXEC",
        "CLOSE_198",
        "RUNTIME_RECEIPT_WRITE_AND_SEAL",
        "CONTROLLER_RO_RECEIPT_SEAL_READBACK",
        "CANDIDATE_RECEIPT_SINK_ADOPTION_DIGEST",
    ],
    "prepare_digest_future_observation": "FORBIDDEN",
    "use_before_commit": "FORBIDDEN",
    "wire_change": "NONE",
}

BOOTSTRAP_RESERVATION_IMPLEMENTATION_CLAUSE = (
    " Split CandidatePrivateSinkReservationV2 from "
    "CandidateReceiptSinkAdoptionV1. The candidate PREPARE_ACK adopted-subset "
    "digest may bind only the fd199 EBADF observation completed before that "
    "ACK. After both ACKs and both COMMITs, exact C5_R2 control flow must "
    "recheck fd199 immediately before dup3(198,199,O_CLOEXEC), prove the same "
    "sink object and OFD, close fd198, write and seal the exact receipt, and "
    "let the controller's retained read-only monitor complete the adoption "
    "digest only after exact seal/readback. Preserve the separate prepare-time "
    "reservation and post-COMMIT adoption digests in L6 for independent replay."
)
BOOTSTRAP_RESERVATION_NEGATIVE_CLAUSE = (
    " Reject a PREPARE_ACK digest that claims the future pre-dup3 observation; "
    "a missing pre-PREPARE fd199 EBADF result; use before COMMIT; a missing or "
    "non-immediate post-COMMIT fd199 check; a substituted fcntl, dup3 or close "
    "callsite; source fd other than 198 or target fd other than 199; a wrong "
    "EBADF result; a substituted sink object or OFD; a missing exact receipt "
    "seal/readback; a C5_R2 program substitution; or an L6 reservation, "
    "adoption, phase, order, digest or equality mismatch."
)

PRODUCER_ARGV = [
    "tetra-control-seal-capture-v10",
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
    "tetra-control-seal-verify-v10",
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

SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v76"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v76"
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v76.json",
    "docs/contracts/release/v1-roadmap-task-io.v76.json",
    "docs/contracts/release/v1-external-capabilities.v75.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v75.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v76.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v76.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v78.json",
    "docs/contracts/release/v1-roadmap-coverage.v76.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v75.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v76.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v75.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v74.json",
    (
        "docs/plans/2026-08-21-tetra-v1-product-orchestration-v76-"
        "v1-042s-bootstrap-reservation-successor.md"
    ),
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v76.json",
    "docs/contracts/release/v1-authority-manifest.v76.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
GLOBAL_PROOF_CASES_PATH = OUTPUT_ORDER[5]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
SOURCE_PATHS = (
    V75_POINTER,
    "scripts/release/v1_0/product_orchestration_v75.py",
    "scripts/release/v1_0/validate-v1-roadmap-v75.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v75_v1_042s_launch_context_successor_test.py"
    ),
    "scripts/release/v1_0/product_orchestration_v76.py",
    "scripts/release/v1_0/validate-v1-roadmap-v76.py",
    (
        "tools/scriptstest/release_v10/"
        "product_orchestration_v76_v1_042s_bootstrap_reservation_successor_test.py"
    ),
    DECISION_PATH,
    C9_PATH,
    C10_PATH,
    L5_PATH,
    L6_PATH,
    PRIOR_SUCCESSOR_PATH,
    SUCCESSOR_PATH,
)
JOURNAL = ".product-orchestration-v76-transaction.json"


def _load_v75_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v75_for_v76", V75_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V75 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V75 = _load_v75_module()
_BASE = _V75._BASE
_PHASE_PROJECTION = _V75._PHASE_PROJECTION
_PATH_REPLACEMENTS = dict(zip(_V75.OUTPUT_ORDER, OUTPUT_ORDER, strict=True))


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V75._json_bytes(value, canonical=canonical)


def _schema_bytes(value: dict[str, Any]) -> bytes:
    return (json.dumps(value, ensure_ascii=False, indent=2) + "\n").encode("utf-8")


def _load(root: Path, relative: str) -> dict[str, Any]:
    return _V75._load(root, relative)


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
        ("product-orchestration-v75", "product-orchestration-v76"),
        ("tetra.v1.roadmap.task-graph.v75", "tetra.v1.roadmap.task-graph.v76"),
        ("tetra.v1.roadmap.task-io.v75", "tetra.v1.roadmap.task-io.v76"),
        ("tetra.v1.external-capabilities.v74", "tetra.v1.external-capabilities.v75"),
        (
            "tetra.v1.roadmap.evidence-contracts.v74",
            "tetra.v1.roadmap.evidence-contracts.v75",
        ),
        (
            "tetra.v1.roadmap.proof-registry.v75",
            "tetra.v1.roadmap.proof-registry.v76",
        ),
        (
            "tetra.v1.roadmap.proof-case-manifest.v75",
            "tetra.v1.roadmap.proof-case-manifest.v76",
        ),
        ("tetra.v1.roadmap.proof-cases.v75", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v77", "tetra.v1.invalidation-graph.v78"),
        ("tetra.v1.roadmap.coverage.v75", "tetra.v1.roadmap.coverage.v76"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v74",
            "tetra.v1.roadmap.local-output-contract-catalog.v75",
        ),
        (
            "tetra.v1.roadmap-authority-registry.v75",
            "tetra.v1.roadmap-authority-registry.v76",
        ),
        (
            "tetra.v1.roadmap.output-content-registry.v74",
            "tetra.v1.roadmap.output-content-registry.v75",
        ),
        (
            "tetra.v1.roadmap.generation-closure.v73",
            "tetra.v1.roadmap.generation-closure.v74",
        ),
        ("tetra.v1.authority-manifest.v75", "tetra.v1.authority-manifest.v76"),
    ):
        value = value.replace(old, new)
    return value


def _insert_mapping_after(
    source: dict[str, Any], after: str, additions: dict[str, Any]
) -> dict[str, Any]:
    result: dict[str, Any] = {}
    inserted = False
    for key, value in source.items():
        result[key] = value
        if key == after:
            for addition, addition_value in additions.items():
                if addition in source:
                    raise ValidationFailure(f"mapping already contains {addition}")
                result[addition] = copy.deepcopy(addition_value)
            inserted = True
    if not inserted:
        raise ValidationFailure(f"mapping anchor is absent: {after}")
    return result


def _insert_required_after(
    required: list[str], after: str, additions: tuple[str, ...]
) -> list[str]:
    if required.count(after) != 1 or any(row in required for row in additions):
        raise ValidationFailure("required-field insertion boundary drifted")
    index = required.index(after) + 1
    return [*required[:index], *additions, *required[index:]]


def render_contract_sources(root: Path) -> dict[str, bytes]:
    c9 = _load(root, C9_PATH)
    c10 = copy.deepcopy(c9)
    c10["$id"] = "https://tetra.invalid/schema/v1/control-seal-capture-contract.v10"
    c10["title"] = (
        "Tetra v1 trace-isolated control-seal capture contract v10 with "
        "causal bootstrap reservation and post-COMMIT sink-adoption closure"
    )
    profiles = c10["properties"]["digest_preimage_profiles"]["const"]
    predecessor_profile = profiles["bootstrap_adopted_subset"]
    if (
        predecessor_profile.get("reservation_domain")
        != "tetra.control-seal.candidate-private-sink-reservation.v1\0"
        or "PRE_DUP3_EBADF_I32LE"
        not in predecessor_profile.get("reservation_preimage", [])
    ):
        raise ValidationFailure("C9 reservation contradiction boundary drifted")
    profiles["bootstrap_adopted_subset"] = copy.deepcopy(RESERVATION_PROFILE)
    c10["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-capture-contract.v10"
    }
    c10["properties"]["producer_argv"] = {"const": PRODUCER_ARGV}
    c10["properties"]["validator_argv"] = {"const": VALIDATOR_ARGV}

    l5 = _load(root, L5_PATH)
    l6 = copy.deepcopy(l5)
    l6["$id"] = (
        "https://tetra.invalid/schema/v1/"
        "control-seal-evidence-launch-receipt.v6"
    )
    l6["title"] = (
        "Tetra v1 control-seal evidence launch receipt v6 with causal "
        "bootstrap reservation and post-COMMIT sink-adoption replay"
    )
    replay_field = "bootstrap_reservation_replay_profile"
    l6["required"] = _insert_required_after(
        l6["required"], "candidate_receipt_sink_adoption_sha256", (replay_field,)
    )
    l6["properties"] = _insert_mapping_after(
        l6["properties"],
        "candidate_receipt_sink_adoption_sha256",
        {replay_field: {"const": L6_REPLAY_PROFILE}},
    )
    l6["properties"]["schema"] = {
        "const": "tetra.v1.control-seal-evidence-launch-receipt.v6"
    }
    return {C10_PATH: _schema_bytes(c10), L6_PATH: _schema_bytes(l6)}


def write_contract_sources(root: Path) -> dict[str, Any]:
    outputs = render_contract_sources(root)
    written: list[str] = []
    for path, payload in outputs.items():
        target = root / path
        if target.exists():
            if target.read_bytes() != payload:
                raise ValidationFailure(f"refuse to overwrite drifted contract source: {path}")
            continue
        target.parent.mkdir(parents=True, exist_ok=True)
        with target.open("xb") as stream:
            stream.write(payload)
        written.append(path)
    return {"mode": "write-contracts", "status": "current", "written": written}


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
    return _V75._authority_read_path(locator)


def _descendants(
    nodes: list[dict[str, Any]],
    edges: list[dict[str, Any]],
    order: list[str],
    source: str,
) -> list[str]:
    return _V75._descendants(nodes, edges, order, source)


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


def _regenerate_input_family(generation: dict[str, Any]) -> None:
    _V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._regenerate_input_family(
        generation, TASK_ID
    )


def _repair_bootstrap_reservation(generation: dict[str, Any]) -> None:
    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    files = detail["files"]
    anchor = "E:" + PRIOR_SUCCESSOR_PATH
    new_markers = ["E:" + C10_PATH, "E:" + L6_PATH, "E:" + SUCCESSOR_PATH]
    if files.count(anchor) != 1 or any(row in files for row in new_markers):
        raise ValidationFailure("V75 bootstrap-reservation source boundary drifted")
    insert_at = files.index(anchor) + 1
    files[insert_at:insert_at] = new_markers

    implementation = detail["implement"][2]
    old_boundary = (
        "Use the exact C9 descriptor-only runtime-input, output-envelope, "
        "execution-identity, pre-trace launch-context and ordered final-ELF-set "
        "closure."
    )
    new_boundary = (
        "Use the exact C10 descriptor-only runtime-input, output-envelope, "
        "execution-identity, pre-trace launch-context and ordered final-ELF-set "
        "closure with a causal prepare-time private-sink reservation and "
        "post-COMMIT sink-adoption proof."
    )
    if (
        implementation.count(OLD_CHAIN) != 1
        or implementation.count("before C9 consumes its SHA-256") != 1
        or implementation.count(old_boundary) != 1
        or BOOTSTRAP_RESERVATION_IMPLEMENTATION_CLAUSE in implementation
    ):
        raise ValidationFailure("V75 active bootstrap-reservation text drifted")
    detail["implement"][2] = (
        implementation.replace(OLD_CHAIN, ACTIVE_CHAIN)
        .replace("before C9 consumes its SHA-256", "before C10 consumes its SHA-256")
        .replace(old_boundary, new_boundary)
        + BOOTSTRAP_RESERVATION_IMPLEMENTATION_CLAUSE
    )

    old_done = detail["done"]
    done_suffix = (
        " CandidatePrivateSinkReservationV2 binds only the pre-PREPARE fd199 "
        "EBADF fact available before the candidate ACK. "
        "CandidateReceiptSinkAdoptionV1 binds the exact post-COMMIT C5_R2 "
        "fcntl/dup3/close path, sink identity and controller read-only receipt "
        "seal/readback, and L6 preserves both causal digests for replay."
    )
    if old_done.count("C9/L5/S3/X3/Y2/V3") != 1 or done_suffix in old_done:
        raise ValidationFailure("V75 C9/L5 done claim drifted")
    detail["done"] = old_done.replace(
        "C9/L5/S3/X3/Y2/V3", "C10/L6/S3/X3/Y2/V3"
    ) + done_suffix
    old_forbidden = detail["forbidden"]
    if BOOTSTRAP_RESERVATION_NEGATIVE_CLAUSE in old_forbidden:
        raise ValidationFailure("V75 bootstrap-reservation negative contract drifted")
    detail["forbidden"] = old_forbidden + BOOTSTRAP_RESERVATION_NEGATIVE_CLAUSE

    task = _io_task(generation["task_io"], TASK_ID)
    for locator in (C10_PATH, L6_PATH, SUCCESSOR_PATH):
        if any(row["locator"] == locator for row in task["paths"]):
            raise ValidationFailure(f"V75 already binds V76 input {locator}")
        task["paths"].append(_authority_read_path(locator))
    task["paths"].sort(key=lambda row: row["locator"].encode("utf-8"))
    if not task["negative_tests"] or task["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V75 task negative contract drifted")
    task["negative_tests"][0] = detail["forbidden"]
    if not task["evidence_requirements"] or task["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V75 task aggregate evidence requirement drifted")
    task["evidence_requirements"][-1] = detail["done"]

    _regenerate_input_family(generation)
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
        raise ValidationFailure("V75 proof negative contract drifted")
    first_rule["summary"] = detail["forbidden"]
    first_rule["provenance_text_sha256"] = hashlib.sha256(
        detail["forbidden"].encode("utf-8")
    ).hexdigest()

    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if evidence["negative_tests"][0] != old_forbidden:
        raise ValidationFailure("V75 evidence negative contract drifted")
    evidence["negative_tests"][0] = detail["forbidden"]
    if evidence["evidence_requirements"][-1] != old_done:
        raise ValidationFailure("V75 evidence aggregate requirement drifted")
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
        "generation": "product-orchestration-v76",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _build_generation(root: Path) -> dict[str, Any]:
    predecessor = _V75.load_generation(root)
    _V75.validate_generation(root, predecessor)
    generation = _replace(copy.deepcopy(predecessor))
    generation["generation"] = "product-orchestration-v76"
    schema_updates = {
        "task_graph": "tetra.v1.roadmap.task-graph.v76",
        "task_io": "tetra.v1.roadmap.task-io.v76",
        "capabilities": "tetra.v1.external-capabilities.v75",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v75",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v76",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v76",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v75"
        ),
    }
    for key, schema in schema_updates.items():
        generation[key].update(
            {"schema": schema, "generation": "product-orchestration-v76"}
        )
    _repair_bootstrap_reservation(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if (
        selector_repair["before"]["case_count"] <= 0
        or selector_repair["after"]["case_count"] != 0
        or selector_repair["changed_case_count"]
        != selector_repair["before"]["case_count"]
    ):
        raise ValidationFailure("V76 versioned selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _proof_cases_for_v1_023i(generation)

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _descendants(nodes, edges, order, SOURCE_PHASE)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v78",
        "generation": "product-orchestration-v76",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": {
            "successor_id": "CONTROL_SEAL_BOOTSTRAP_RESERVATION_SUCCESSOR_V1",
            "owner_task_id": "V1-100",
            "source_phase_id": SOURCE_PHASE,
            "next_ready_phase_id": NEXT_READY_PHASE,
            "reason": "V1_042S_C9_PREPARE_ACK_CLAIMS_FUTURE_FD199_OBSERVATION",
            "observed_failure_codes": [
                "V1_042S_C9_PREPARE_DIGEST_FUTURE_OBSERVATION",
                "V1_042S_C9_PREPARE_BEFORE_COMMIT",
                "V1_042S_C9_PRIVATE_SINK_ADOPTION_AFTER_COMMIT",
                "V1_042S_C9_USE_BEFORE_COMMIT_FORBIDDEN",
                "V1_042S_L5_CAUSAL_REPLAY_AMBIGUOUS",
            ],
            "mismatched_task_ids": [TASK_ID],
            "decision_successor_path": SUCCESSOR_PATH,
            "repaired_authority_locators": list(OUTPUT_ORDER),
            "repaired_contract_fields": [
                "control_seal_c10_private_sink_reservation_v2",
                "control_seal_c10_post_commit_sink_adoption_v1",
                "control_seal_c10_no_future_observation_in_prepare_digest",
                "control_seal_c10_exact_c5_r2_adoption_control_flow",
                "control_seal_l6_causal_reservation_adoption_replay",
                "control_seal_l6_controller_ro_seal_readback_completion",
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
        raise ValidationFailure("WK-EXE-02 V76 product runner ownership drifted")
    for task in generation["task_io"]["tasks"]:
        command = next(
            row for row in task["commands"] if row["class"] == "mutation_runner"
        )
        if command["argv"] != _mutation_argv(task["task_id"]):
            raise ValidationFailure(
                f"{task['task_id']} V76 mutation authority is stale"
            )
        paths = {row["locator"]: row for row in task["paths"]}
        if _BASE.STALE_CORPUS_PATH in paths or not _BASE.EXECUTOR_PATHS.issubset(paths):
            raise ValidationFailure(
                f"{task['task_id']} V76 product runner owner path drifted"
            )


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues:
        raise ValidationFailure(
            "V76 selector identity mismatch: " + ", ".join(selector_issues[:8])
        )
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure(
            "V76 proof-reference closure mismatch: "
            + ", ".join(sorted(set(mismatches)))
        )
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V76 {key} digest closure drifted")

    predecessor = _V75.load_generation(root)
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
        raise ValidationFailure("V76 V1-042S selector delta is not exact")
    expected_delta = (
        input_delta * len(current_families["U02-INPUT"]["operator_bindings"])
    )
    if expected_delta != 9:
        raise ValidationFailure("V76 V1-042S proof-case delta is not nine")
    for task_id, manifest in current_manifests.items():
        expected = len(old_manifests[task_id]["cases"])
        if task_id == TASK_ID:
            expected += expected_delta
        if len(manifest["cases"]) != expected:
            raise ValidationFailure(f"V76 {task_id} proof-case cardinality drifted")
    if (
        generation["proof_cases"]["expanded_case_count"]
        != predecessor["proof_cases"]["expanded_case_count"] + expected_delta
    ):
        raise ValidationFailure("V76 global proof-case cardinality drifted")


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
        or scoped.get("generation") != "product-orchestration-v76"
        or scoped.get("product_task_count") != 1
        or scoped.get("bootstrap_task_count") != 0
        or scoped.get("unified_task_count") != 1
        or scoped.get("expanded_case_count") != len(expected["cases"])
        or scoped.get("task_case_manifests") != [expected]
    ):
        raise ValidationFailure("V76 scoped V1-023I registry drifted")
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
            raise ValidationFailure(f"V76 proof input binding drifted: {locator}")
    command = next(
        row
        for row in task["commands"]
        if row["id"] == "V1-023I.domain_validator.0"
    )
    proof_index = command["argv"].index("--proof-cases") + 1
    if command["argv"][proof_index] != SCOPED_PROOF_CASES_PATH:
        raise ValidationFailure("V76 V1-023I command lost scoped registry")


def _validate_runtime_schema(root: Path) -> None:
    _V75._validate_runtime_schema(root)
    if hashlib.sha256((root / C9_PATH).read_bytes()).hexdigest() != C9_SHA256:
        raise ValidationFailure("immutable C9 predecessor drifted")
    if hashlib.sha256((root / L5_PATH).read_bytes()).hexdigest() != L5_SHA256:
        raise ValidationFailure("immutable L5 predecessor drifted")

    rendered = render_contract_sources(root)
    for path, expected in rendered.items():
        if not (root / path).is_file() or (root / path).read_bytes() != expected:
            raise ValidationFailure(f"V76 contract source drifted: {path}")

    c9 = _load(root, C9_PATH)
    c10 = _load(root, C10_PATH)
    c9_properties = c9.get("properties", {})
    c10_properties = c10.get("properties", {})
    retained_drift = [
        name
        for name, value in c9_properties.items()
        if name
        not in {
            "schema",
            "producer_argv",
            "validator_argv",
            "digest_preimage_profiles",
        }
        and c10_properties.get(name) != value
    ]
    expected_profiles = copy.deepcopy(
        c9_properties["digest_preimage_profiles"]["const"]
    )
    predecessor_profile = expected_profiles["bootstrap_adopted_subset"]
    if (
        predecessor_profile.get("candidate_extension")
        != "FD199_EBADF_PROOF_SHA32||CANDIDATE_FD3_BINDING32"
        or predecessor_profile.get("reservation_domain")
        != "tetra.control-seal.candidate-private-sink-reservation.v1\0"
        or predecessor_profile.get("reservation_preimage")
        != [
            "DOMAIN",
            "ATTEMPT32",
            "GENERATION32",
            "FD_199_U32LE",
            "PRE_PREPARE_EBADF_I32LE",
            "PRE_DUP3_EBADF_I32LE",
            "FCNTL_CALLSITE_SHA32",
        ]
    ):
        raise ValidationFailure("C9 future-observation contradiction drifted")
    expected_profiles["bootstrap_adopted_subset"] = copy.deepcopy(
        RESERVATION_PROFILE
    )
    if (
        c10.get("$schema") != c9.get("$schema")
        or c10.get("$id")
        != "https://tetra.invalid/schema/v1/control-seal-capture-contract.v10"
        or c10.get("title")
        != (
            "Tetra v1 trace-isolated control-seal capture contract v10 with "
            "causal bootstrap reservation and post-COMMIT sink-adoption closure"
        )
        or c10.get("type") != "object"
        or c10.get("additionalProperties") is not False
        or c10.get("$defs") != c9.get("$defs")
        or c10.get("required") != c9.get("required")
        or set(c10.get("required", [])) != set(c10_properties)
        or set(c10_properties) != set(c9_properties)
        or retained_drift
        or c10_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-capture-contract.v10"
        or c10_properties.get("producer_argv", {}).get("const") != PRODUCER_ARGV
        or c10_properties.get("validator_argv", {}).get("const") != VALIDATOR_ARGV
        or c10_properties.get("digest_preimage_profiles", {}).get("const")
        != expected_profiles
        or "PRE_DUP3_EBADF_I32LE"
        in RESERVATION_PROFILE["reservation_preimage"]
        or RESERVATION_PROFILE["adoption_completion"]
        != "AFTER_CONTROLLER_RO_RECEIPT_SEAL_READBACK"
    ):
        raise ValidationFailure("C10 bootstrap-reservation schema drifted")

    l5 = _load(root, L5_PATH)
    l6 = _load(root, L6_PATH)
    l5_properties = l5.get("properties", {})
    l6_properties = l6.get("properties", {})
    replay_field = "bootstrap_reservation_replay_profile"
    retained_l6_drift = [
        name
        for name, value in l5_properties.items()
        if name != "schema" and l6_properties.get(name) != value
    ]
    if (
        l6.get("$schema") != l5.get("$schema")
        or l6.get("$id")
        != (
            "https://tetra.invalid/schema/v1/"
            "control-seal-evidence-launch-receipt.v6"
        )
        or l6.get("title")
        != (
            "Tetra v1 control-seal evidence launch receipt v6 with causal "
            "bootstrap reservation and post-COMMIT sink-adoption replay"
        )
        or l6.get("type") != "object"
        or l6.get("additionalProperties") is not False
        or l6.get("$defs") != l5.get("$defs")
        or set(l6.get("required", [])) != set(l6_properties)
        or set(l6.get("required", [])) - set(l5.get("required", []))
        != {replay_field}
        or set(l6_properties) - set(l5_properties) != {replay_field}
        or retained_l6_drift
        or l6_properties.get("schema", {}).get("const")
        != "tetra.v1.control-seal-evidence-launch-receipt.v6"
        or l6_properties.get(replay_field, {}).get("const") != L6_REPLAY_PROFILE
        or L6_REPLAY_PROFILE["prepare_digest_future_observation"] != "FORBIDDEN"
        or L6_REPLAY_PROFILE["wire_change"] != "NONE"
    ):
        raise ValidationFailure("L6 causal bootstrap replay schema drifted")


def _validate_successor_contract(
    root: Path, generation: dict[str, Any]
) -> None:
    _validate_runtime_schema(root)
    new_locators = {C10_PATH, L6_PATH, SUCCESSOR_PATH}
    graph_ids = {
        task["id"]
        for task in generation["task_graph"]["tasks"]
        if any(
            "E:" + locator in task["authored_task_detail"]["files"]
            for locator in new_locators
        )
    }
    io_ids = {
        task["task_id"]
        for task in generation["task_io"]["tasks"]
        if any(row["locator"] in new_locators for row in task["paths"])
    }
    if graph_ids != {TASK_ID} or io_ids != {TASK_ID}:
        raise ValidationFailure("V76 successor input task set is not exact")

    detail = _graph_task(generation["task_graph"], TASK_ID)["authored_task_detail"]
    implementation = detail["implement"][2]
    if (
        any(
            "E:" + path not in detail["files"]
            for path in (
                C9_PATH,
                C10_PATH,
                L5_PATH,
                L6_PATH,
                PRIOR_SUCCESSOR_PATH,
                SUCCESSOR_PATH,
            )
        )
        or ACTIVE_CHAIN not in implementation
        or OLD_CHAIN in implementation
        or "before C9 consumes its SHA-256" in implementation
        or "before C10 consumes its SHA-256" not in implementation
        or "CandidatePrivateSinkReservationV2" not in implementation
        or "CandidateReceiptSinkAdoptionV1" not in implementation
        or BOOTSTRAP_RESERVATION_IMPLEMENTATION_CLAUSE not in implementation
        or BOOTSTRAP_RESERVATION_NEGATIVE_CLAUSE not in detail["forbidden"]
        or "C10/L6/S3/X3/Y2/V3" not in detail["done"]
    ):
        raise ValidationFailure(
            "V76 V1-042S authored bootstrap reservation drifted"
        )

    task = _io_task(generation["task_io"], TASK_ID)
    paths = {row["locator"]: row for row in task["paths"]}
    for locator in new_locators:
        if paths.get(locator) != _authority_read_path(locator):
            raise ValidationFailure(f"V76 task input drifted: {locator}")
    if not task["negative_tests"] or task["negative_tests"][0] != detail["forbidden"]:
        raise ValidationFailure("V76 task negative contract drifted")

    proof = _proof_contract(generation["proof_modules"], TASK_ID)
    read_inputs = sorted(
        [row["locator"] for row in task["paths"] if row["access"] != "write"],
        key=str.encode,
    )
    if any(row["input_locator_ids"] != read_inputs for row in proof["done_claims"]):
        raise ValidationFailure("V76 proof input closure drifted")
    evidence = _evidence_contract(generation["evidence"], TASK_ID)
    if (
        evidence["negative_tests"][0] != detail["forbidden"]
        or task["evidence_requirements"][-1] != detail["done"]
        or evidence["evidence_requirements"][-1] != detail["done"]
    ):
        raise ValidationFailure("V76 proof/evidence text projection drifted")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    if hashlib.sha256((root / V75_POINTER).read_bytes()).hexdigest() != V75_POINTER_SHA256:
        raise ValidationFailure("immutable Product V75 predecessor drift")
    if generation.get("generation") != "product-orchestration-v76":
        raise ValidationFailure("V76 generation identity mismatch")
    expected_schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v76",
        "task_io": "tetra.v1.roadmap.task-io.v76",
        "capabilities": "tetra.v1.external-capabilities.v75",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v75",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v76",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v76",
        "local_output_catalog": (
            "tetra.v1.roadmap.local-output-contract-catalog.v75"
        ),
    }
    for key, schema in expected_schemas.items():
        if generation[key].get("schema") != schema:
            raise ValidationFailure(f"V76 {key} schema mismatch")
        if generation[key].get("generation") != "product-orchestration-v76":
            raise ValidationFailure(f"V76 {key} generation mismatch")
    encoded = json.dumps(generation, ensure_ascii=False, sort_keys=True)
    stale = [
        old
        for old, new in _PATH_REPLACEMENTS.items()
        if old != new and old in encoded
    ]
    if stale:
        raise ValidationFailure(
            "stale V75 authority locator remains: " + ", ".join(stale)
        )
    _validate_proof_closure(root, generation)
    _validate_runner_ownership(generation)
    _validate_scoped_registry(generation)
    _validate_successor_contract(root, generation)
    try:
        _V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._validate_repair(
            generation
        )
        _V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._validate_affected_tasks(
            generation
        )
        _V75._V74._V73._V72._V71._V70._V69._V68._V67._V66._V65._V64._V63._V62._validate_v1_042_contract(
            generation
        )
    except RuntimeError as error:
        raise ValidationFailure(str(error)) from error

    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    descendants = _descendants(nodes, edges, order, SOURCE_PHASE)
    invalidation = generation["invalidation"]
    successor = invalidation.get("authority_successor_invalidation", {})
    if (
        invalidation.get("schema") != "tetra.v1.invalidation-graph.v78"
        or invalidation.get("generation") != "product-orchestration-v76"
        or invalidation.get("phase_nodes") != nodes
        or invalidation.get("phase_edges") != edges
        or invalidation.get("phase_topological_order") != order
        or invalidation.get("phase_node_count") != len(nodes)
        or invalidation.get("phase_edge_count") != len(edges)
        or invalidation.get("phase_cycle_count") != 0
        or successor.get("successor_id")
        != "CONTROL_SEAL_BOOTSTRAP_RESERVATION_SUCCESSOR_V1"
        or successor.get("owner_task_id") != "V1-100"
        or successor.get("source_phase_id") != SOURCE_PHASE
        or successor.get("next_ready_phase_id") != NEXT_READY_PHASE
        or successor.get("reason")
        != "V1_042S_C9_PREPARE_ACK_CLAIMS_FUTURE_FD199_OBSERVATION"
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
        raise ValidationFailure("V76 successor invalidation closure mismatch")
    for retained in (
        "V1-023I#implementation",
        "V1-032R#implementation",
        "V1-040#implementation",
        "V1-041#implementation",
        "V1-042#implementation",
        "V1-076A#implementation",
    ):
        if retained in descendants:
            raise ValidationFailure(f"V76 invalidated retained phase {retained}")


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
        "# Tetra v1 Product Orchestration V76 bootstrap-reservation repair\n\n"
        "V76 preserves immutable V75 and completed work outside the V1-042S "
        "descendant closure. C10 removes the impossible future pre-dup3 "
        "observation from the candidate PREPARE_ACK digest. "
        "CandidatePrivateSinkReservationV2 binds the pre-PREPARE fd199 check. "
        "CandidateReceiptSinkAdoptionV1 binds the post-COMMIT C5_R2 "
        "fcntl/dup3/close path, exact sink identity and controller read-only "
        "receipt seal/readback. L6 preserves both causal digests and their "
        "ordering. C9, L5 and all prior manifests remain immutable historical "
        "inputs.\n"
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
            "schema": "tetra.v1.roadmap-authority-registry.v76",
            "generation": "product-orchestration-v76",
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
            "schema": "tetra.v1.roadmap.output-content-registry.v75",
            "generation": "product-orchestration-v76",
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
            "schema": "tetra.v1.roadmap.generation-closure.v74",
            "generation": "product-orchestration-v76",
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
        b"tetra-product-orchestration-v76\0"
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
            "schema": "tetra.v1.authority-manifest.v76",
            "manifest_version": 76,
            "generation": "product-orchestration-v76",
            "active": True,
            "predecessor": {
                "path": V75_POINTER,
                "sha256": V75_POINTER_SHA256,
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
        raise ValidationFailure("partial or reordered V76 generation")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }:
            raise ValidationFailure(f"mixed or stale V76 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {
            "path": path,
            "bytes_u64": str(len(payload)),
            "sha256": hashlib.sha256(payload).hexdigest(),
        }:
            raise ValidationFailure(f"V76 renderer source binding drift: {path}")
    if outputs[ACTIVE_POINTER] != _json_bytes(manifest, canonical=True):
        raise ValidationFailure("V76 active manifest is not canonical JSON")


def _matches_output(path: Path, expected: bytes) -> bool:
    return _V75._matches_output(path, expected)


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
                "authoritative V76 successor differs: " + ", ".join(stale)
            )
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V76 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v76-stage-", dir=root))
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
                "published V76 member differs: " + ", ".join(stale)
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
            "Product Orchestration V76 bootstrap-reservation successor renderer"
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
        print(f"product-orchestration-v76: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
