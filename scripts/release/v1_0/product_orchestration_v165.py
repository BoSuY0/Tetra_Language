#!/usr/bin/env python3
"""Render Product V165 with the Native V56 MarkupSafe provenance repair."""

from __future__ import annotations

import argparse
import copy
import gc
import hashlib
import importlib.util
import json
import os
from pathlib import Path, PurePosixPath
import shutil
import tempfile
from typing import Any


class ValidationFailure(RuntimeError):
    """The V165 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V164_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v164.py"
V164_POINTER = "docs/contracts/release/v1-authority-manifest.v164.json"
V164_POINTER_SHA256 = "c97d7b18b0d05feca49544cd88b5074f7a6013d39c12ba314dca27b2de5e75c0"
V164_SOURCE_COMMIT = "7da9d9b0d85011ba72836c4ed1a3e4cc042320e2"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_markupsafe_provenance_artifact_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v56.md"
NATIVE_AUTHORITY_SHA256 = "ac4dc7c22fe88b45d9e571315e6db0e7c5ea9e9f0fe48cd072fc8084dd8120a5"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v55/failed-attempts/"
    "HOST_I-V164-e4bc3d39-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v55/diagnostics/"
    "markupsafe-provenance-artifact-authority-repair-v165.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v56.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v56_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v56_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v56_markupsafe_provenance_artifact_authority_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v56/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v56/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v42.json"
RECIPE_SHA256 = "b03626f33e8d1c832590db7fdc350f19762c718f601548c6ecd3dfd244bd69cf"
RECIPE_ID = "085cdb4c83d9d686c3f1a23527164c1c6a7ea1776b3f0961ed33a3b2edb42c1a"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v41.json"
REGISTRY_SHA256 = "a356a9dd873abd93d95d163ddf7ef3f9deaae749a388675defa747a5233d5607"
REGISTRY_ID = "2b7144470a90739b3a6a8b6902b1ca3c54a0459f6826a74def262cda3b990cac"
DESTINATION_SET_SHA256 = "ce795ddde8bdf1c8837b7b99788c537109b1ff5ae7119ffccbcfbd7bcdda69d8"
ATTEMPT_ID = "HOST_I-V164-ATTEMPT-cc07c0ff-ee8b-48c7-8509-0f4950b8f1c8"
CAPTURE_ATTEMPT_ID = "e4bc3d3987b198df3b4e211592aa27b6a74b01c8384feecb46db905e4c5a0b8f"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v165"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v165"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V164 = _load_module(V164_MODULE_PATH, "tetra_product_orchestration_v164_for_v165")
_BASE = _V164._BASE
_PHASE_PROJECTION = _V164._PHASE_PROJECTION
_DESCENDANTS = _V164._DESCENDANTS
V164_OUTPUT_ORDER = _V164.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V164.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v165.json",
    "docs/contracts/release/v1-roadmap-task-io.v165.json",
    "docs/contracts/release/v1-external-capabilities.v161.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v161.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v165.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v165.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v166.json",
    "docs/contracts/release/v1-roadmap-coverage.v165.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v161.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v165.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v161.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v160.json",
    "docs/plans/2026-08-29-tetra-v1-product-orchestration-v165-"
    "native-source-capture-markupsafe-provenance-artifact-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v165.json",
    "docs/contracts/release/v1-authority-manifest.v165.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V165_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v165_native_source_capture_markupsafe_provenance_artifact_"
    "authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V164.SOURCE_PATHS,
    V164_POINTER,
    "scripts/release/v1_0/product_orchestration_v165.py",
    "scripts/release/v1_0/validate-v1-roadmap-v165.py",
    V165_TEST_PATH,
    SUCCESSOR_PATH,
    FAILURE_PATH,
    DIAGNOSTIC_PATH,
    KIT_LAUNCHER_PATH,
    KIT_LAUNCHER_TEST_PATH,
    NATIVE_AUTHORITY_PATH,
    NATIVE_RENDERER_PATH,
    NATIVE_TEST_PATH,
    PRODUCER_PATH,
    PRODUCER_TEST_PATH,
    RECIPE_PATH,
    REGISTRY_PATH,
    RUNNER_PATH,
    RUNNER_TEST_PATH,
    "docs/contracts/release/native-bootstrap-recipe.v42.schema.json",
    "docs/contracts/release/native-command-source-registry.v41.schema.json",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
))))
_PATH_REPLACEMENTS = dict(zip(V164_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V164_RECEIPT_CONSUMED", "V165_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V55_FAILURE_RECEIPT_ONLY", "V56_NEW_WRITE_ONLY"),
    (TASK_ID, "latest_capture_failure_class", "MARKUPSAFE_PROVENANCE_SIZE_AND_DIGEST_AUTHORITY_STALE", "EXACT_PROVENANCE_BYTES_AND_DIGEST_AUTHORITY_SUCCESSOR"),
    (TASK_ID, "network_state", "STARTED_RESPONSE_BODY_SIZE_REJECTED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "producer_diagnostic", "RECEIVED_SHA256_PRESENT", "UNCHANGED_FAIL_CLOSED_DIAGNOSTIC"),
    (TASK_ID, "recipe_registry_destination", "V55_RECIPE_V41_REGISTRY_V40", "V56_RECIPE_V42_REGISTRY_V41"),
    (TASK_ID, "source_and_acceptance_authority", "MARKUPSAFE_PROVENANCE_9208_826B", "MARKUPSAFE_PROVENANCE_9209_43F6_WITH_PEP740_UNCHANGED"),
)))
JOURNAL = ".product-orchestration-v165-transaction.json"
_V164_CACHE: dict[str, Any] | None = None
_V164_CACHE_ROOT: Path | None = None
_V165_CACHE: dict[str, Any] | None = None
_V165_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V164._json_bytes(value, canonical=canonical)


def _matches_output(path: Path, expected: bytes) -> bool:
    return path.is_file() and path.read_bytes() == expected


def _digest(path: Path) -> str:
    return hashlib.sha256(path.read_bytes()).hexdigest()


def _repair_rows_digest() -> str:
    return hashlib.sha256(
        "".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()
    ).hexdigest()


def _path_set_digest() -> str:
    return hashlib.sha256("".join(path + "\n" for path in SOURCE_PATHS).encode()).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    result = hashlib.sha256(b"tetra-v165-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V165 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V165 source path is invalid: {path}")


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
        ("product-orchestration-v164", "product-orchestration-v165"),
        ("tetra.v1.roadmap.task-graph.v164", "tetra.v1.roadmap.task-graph.v165"),
        ("tetra.v1.roadmap.task-io.v164", "tetra.v1.roadmap.task-io.v165"),
        ("tetra.v1.external-capabilities.v160", "tetra.v1.external-capabilities.v161"),
        ("tetra.v1.roadmap.evidence-contracts.v160", "tetra.v1.roadmap.evidence-contracts.v161"),
        ("tetra.v1.roadmap.proof-registry.v164", "tetra.v1.roadmap.proof-registry.v165"),
        ("tetra.v1.roadmap.proof-case-manifest.v164", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v164", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v165", "tetra.v1.roadmap.invalidation-dag.v166"),
        ("tetra.v1.roadmap.coverage.v164", "tetra.v1.roadmap.coverage.v165"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v160", "tetra.v1.roadmap.local-output-contract-catalog.v161"),
        ("tetra.v1.roadmap-authority-registry.v164", "tetra.v1.roadmap-authority-registry.v165"),
        ("tetra.v1.roadmap.output-content-registry.v160", "tetra.v1.roadmap.output-content-registry.v161"),
        ("tetra.v1.roadmap.generation-closure.v159", "tetra.v1.roadmap.generation-closure.v160"),
        ("tetra.v1.authority-manifest.v164", "tetra.v1.authority-manifest.v165"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v164_snapshot(root: Path) -> None:
    global _V164_CACHE, _V164_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V164_POINTER) != V164_POINTER_SHA256:
        raise ValidationFailure("immutable Product V164 predecessor drift")
    if _V164_CACHE is None or _V164_CACHE_ROOT != root:
        manifest = json.loads((root / V164_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v164"
            or manifest.get("manifest_version") != 164
            or manifest.get("content_row_count") != len(V164_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V164 manifest shape drift")
        expected_paths = list(V164_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V164 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V164 content drift: {row['path']}")
        generation = _V164.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V164 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V164 proof closure drift")
        _V164_CACHE, _V164_CACHE_ROOT = generation, root


def load_v164_generation(root: Path) -> dict[str, Any]:
    validate_v164_snapshot(root)
    if _V164_CACHE is None:
        raise ValidationFailure("validated Product V164 predecessor is absent")
    return copy.deepcopy(_V164_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-markupsafe-provenance-artifact-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-MARKUPSAFE-PROVENANCE-ARTIFACT-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V164_POINTER}",
        f"predecessor_sha256={V164_POINTER_SHA256}",
        f"predecessor_source_commit={V164_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        f"latest_failed_capture_attempt={CAPTURE_ATTEMPT_ID}",
        "latest_failed_attempt_class=SOURCE_ARTIFACT_SIZE_MISMATCH",
        "latest_failed_attempt_analysis=MARKUPSAFE_PROVENANCE_ARTIFACT_SIZE_AND_DIGEST_AUTHORITY_STALE",
        "latest_failed_attempt_network=STARTED_RESPONSE_BODY_SIZE_REJECTED",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS",
        "latest_failed_attempt_source_id=SL-MARKUPSAFE-3_0_3",
        "latest_failed_attempt_object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE",
        "latest_failed_attempt_expected_bytes=9208",
        "latest_failed_attempt_expected_sha256=826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9",
        "latest_failed_attempt_received_bytes=9209",
        "latest_failed_attempt_received_sha256=43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315",
        f"latest_failed_attempt_evidence={FAILURE_PATH}",
        f"latest_failed_attempt_evidence_sha256={_digest(ROOT / FAILURE_PATH)}",
        f"repair_diagnostic={DIAGNOSTIC_PATH}",
        f"repair_diagnostic_sha256={_digest(ROOT / DIAGNOSTIC_PATH)}",
        "repair_diagnostic_evidence_class=EXACT_AUTHORITY_REPAIR_DIAGNOSIS_ONLY",
        f"native_authority={NATIVE_AUTHORITY_PATH}",
        f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        f"capture_producer={PRODUCER_PATH}",
        f"capture_producer_sha256={_digest(ROOT / PRODUCER_PATH)}",
        "markupsafe_provenance_authority_change=9208_826B_TO_9209_43F6",
        "capture_diagnostic_change=NONE_KEEP_V55_SANITIZED_RECEIVED_SHA256",
        "capture_acceptance_change=NONE_KEEP_PEP740_DSSE_REKOR_FULCIO_CT_FAIL_CLOSED_VALIDATION",
        "network_authority_change=NONE",
        "payload_authority_change=NONE",
        "source_url_recording=FORBIDDEN",
        "query_value_recording=FORBIDDEN",
        "payload_byte_recording=FORBIDDEN",
        f"kit_launcher_renderer={KIT_LAUNCHER_PATH}",
        f"kit_launcher_renderer_sha256={_digest(ROOT / KIT_LAUNCHER_PATH)}",
        f"intel_output={INTEL_OUTPUT}",
        f"amd_output={AMD_OUTPUT}",
        f"recipe={RECIPE_PATH}",
        f"recipe_sha256={RECIPE_SHA256}",
        f"recipe_id={RECIPE_ID}",
        f"command_registry={REGISTRY_PATH}",
        f"command_registry_id={REGISTRY_ID}",
        f"destination_set_sha256={DESTINATION_SET_SHA256}",
        "native_authority_change=V56_MARKUPSAFE_PROVENANCE_BYTES_AND_DIGEST_ONLY",
        "recipe_registry_destination_change=V55_V41_V40_TO_V56_V42_V41",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V165_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "amd_capture=WAIT_FOR_INTEL_SUCCESS",
        "external_publication=NOT_AUTHORIZED",
        f"source_path_count={len(SOURCE_PATHS)}",
        f"source_path_set_sha256={_path_set_digest()}",
        f"repair_row_count={len(REPAIR_ROWS)}",
        f"repair_row_set_sha256={_repair_rows_digest()}",
        "",
    ))


def _decision_text() -> str:
    rows = "".join("|".join(row) + "\n" for row in REPAIR_ROWS)
    return (
        "# Native source capture MarkupSafe provenance artifact authority successor\n\n"
        "Product V165 preserves immutable Product V164 and all forty-seven consumed "
        "HOST_I attempts. The V164 capture passed the exact V55 acquisition and response-override "
        "authority, then failed closed on the MarkupSafe provenance object with "
        "SOURCE_ARTIFACT_SIZE_MISMATCH after the network started. The response set and CAS stayed "
        "empty. The sealed failure identifies source SL-MARKUPSAFE-3_0_3, object "
        "AUTH-MARKUPSAFE-3_0_3-PROVENANCE, 9208 expected bytes, 9209 received bytes, and received "
        "SHA-256 43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315. "
        "The V41 authority expected SHA-256 826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9. "
        "The V164 capability receipt is permanently consumed. No retry is permitted.\n\n"
        "The exact received byte count and digest are sufficient for a narrow authority successor because "
        "the source ID, object ID, origin, path, and authentication profile are unchanged, and the next "
        "capture must still validate the complete PEP 740 DSSE, Rekor, Fulcio, and certificate-transparency "
        "chain. Native V56 changes only the MarkupSafe provenance object from 9208 bytes and SHA-256 826b5d3d "
        "to 9209 bytes and SHA-256 43f66187. It does not change a source URL, network rule, redirect, signer "
        "identity, authentication profile, or payload-validation rule. Native V55 stays immutable and "
        "historical. Recipe V42 and registry V41 preserve every other V55 tuple. Every mutation remains fail closed. "
        "A future Intel attempt "
        "needs separate Product V165 authority and one fresh independently verified "
        "non-fixture receipt. AMD still waits for Intel success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_MARKUPSAFE_PROVENANCE_ARTIFACT_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_MARKUPSAFE_PROVENANCE_ARTIFACT_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_MARKUPSAFE_PROVENANCE_ARTIFACT_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_MARKUPSAFE_PROVENANCE_ARTIFACT_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V165 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V165 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or failure.get("authority_generation") != "product-orchestration-v164"
        or failure.get("source_commit") != V164_SOURCE_COMMIT
        or failure.get("authority_manifest_sha256") != V164_POINTER_SHA256
        or failure.get("failure_class") != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or failure.get("analyzed_failure_kind")
        != "MARKUPSAFE_PROVENANCE_ARTIFACT_SIZE_AND_DIGEST_AUTHORITY_STALE"
        or failure.get("failure_message")
        != (
            "SOURCE_ARTIFACT_SIZE_MISMATCH: source artifact size mismatch: "
            "source_id=SL-MARKUPSAFE-3_0_3 "
            "object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE "
            "expected_bytes=9208 received_bytes=9209 "
            "received_sha256=43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315"
        )
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("network_capture_started") is not True
        or failure.get("capture_output_created") is not True
        or failure.get("amd_capture_started") is not False
        or failure.get("cas_regular_file_count") != 0
        or failure.get("response_set_bytes") != 0
        or failure.get("source_id") != "SL-MARKUPSAFE-3_0_3"
        or failure.get("object_id") != "AUTH-MARKUPSAFE-3_0_3-PROVENANCE"
        or failure.get("expected_artifact_bytes") != 9208
        or failure.get("expected_artifact_sha256")
        != "826b5d3da9af488e8d4100ba99cdf202a876a5040f9c050e47d6d451f42507b9"
        or failure.get("received_artifact_bytes") != 9209
        or failure.get("received_artifact_sha256")
        != "43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315"
        or failure.get("source_id_observed") is not True
        or failure.get("object_id_observed") is not True
        or failure.get("expected_artifact_bytes_observed") is not True
        or failure.get("received_artifact_bytes_observed") is not True
        or failure.get("received_artifact_sha256_observed") is not True
        or failure.get("source_url_observed") is not False
        or failure.get("query_values_recorded") is not False
        or failure.get("payload_bytes_recorded") is not False
        or failure.get("response_body_received_inferred_from_failure_class") is not True
        or failure.get("transport_connection_established_inferred_from_failure_class") is not True
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V164 MarkupSafe provenance failed-attempt evidence drift")
    observed = diagnostic.get("observed_failure", {})
    root_cause = diagnostic.get("root_cause", {})
    successor = diagnostic.get("selected_successor", {})
    if (
        diagnostic.get("schema")
        != "tetra.v1.native-source-capture-markupsafe-provenance-artifact-authority-diagnosis.v1"
        or observed.get("capture_attempt_id") != failure.get("capture_attempt_id")
        or observed.get("failure_class") != failure.get("failure_class")
        or observed.get("source_id") != failure.get("source_id")
        or observed.get("object_id") != failure.get("object_id")
        or observed.get("expected_artifact_bytes") != failure.get("expected_artifact_bytes")
        or observed.get("received_artifact_bytes") != failure.get("received_artifact_bytes")
        or observed.get("expected_artifact_sha256") != failure.get("expected_artifact_sha256")
        or observed.get("received_artifact_sha256") != failure.get("received_artifact_sha256")
        or root_cause.get("confirmed")
        != "MARKUPSAFE_3_0_3_PYPI_PROVENANCE_OBJECT_BYTES_AND_DIGEST_CHANGED_AT_THE_EXISTING_AUTHORIZED_ENDPOINT"
        or root_cause.get("safety_boundary")
        != "UPDATE_ONLY_THE_EXISTING_MARKUPSAFE_PROVENANCE_OBJECT_BYTES_AND_SHA256_AND_KEEP_PEP740_DSSE_REKOR_FULCIO_CT_VALIDATION_FAIL_CLOSED"
        or successor.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V56"
        or successor.get("implementation")
        != "BIND_MARKUPSAFE_PROVENANCE_OBJECT_TO_9209_BYTES_AND_SHA256_43F66187"
        or successor.get("source_identity_changed") is not False
        or successor.get("source_url_or_path_changed") is not False
        or successor.get("network_policy_changed") is not False
        or successor.get("authentication_profile_changed") is not False
        or successor.get("payload_validation_changed") is not False
        or successor.get("pep740_validation_remains_required") is not True
        or successor.get("new_capture_required_for_cryptographic_acceptance") is not True
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V165 MarkupSafe provenance authority diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v56_for_v165")
    rendered = launcher.render_run_site().decode()
    rendered_package = launcher.render_package_evidence().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or INTEL_OUTPUT not in rendered_package or AMD_OUTPUT not in rendered_package
        or "tetra-v165-$site-evidence.tar.gz" not in rendered_package
        or "native-toolchain-v55/source-intel" in rendered
        or "native-toolchain-v55/source-amd" in rendered
        or "native-toolchain-v55/" in rendered_package
    ):
        raise ValidationFailure("V165 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    renderer = (root / NATIVE_RENDERER_PATH).read_text()
    if (
        'decisionID             = "TD-010F-A8-PRODUCT-CAPSULE-V56"' not in producer
        or "contract.ValidateExecutableRecipeV42" not in producer
        or "contract.ValidateExecutableRecipeV41" not in producer
        or "authorityDecisionID == decisionID || authorityDecisionID == v55DecisionID" not in producer
        or "source artifact size mismatch: source_id=%s object_id=%s expected_bytes=%d received_bytes=%d received_sha256=%s" not in producer
        or "sourceID, objectIDValue, expectedBytes, written, digest" not in producer
    ):
        raise ValidationFailure("V165 MarkupSafe provenance producer drift")
    if (
        'DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V56"' not in renderer
        or 'PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V55"' not in renderer
        or "native-bootstrap-recipe.v42" not in renderer
        or "native-command-source-registry.v41" not in renderer
        or '"bytes": 9209' not in renderer
        or "43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315" not in renderer
    ):
        raise ValidationFailure("V165 Native V56 renderer drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V165 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V165 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V165 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v165"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V56",
        "integration_state": "ACTIVE_V56_MARKUPSAFE_PROVENANCE_ARTIFACT_AUTHORITY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v165",
        "task_io": "tetra.v1.roadmap.task-io.v165",
        "capabilities": "tetra.v1.external-capabilities.v161",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v161",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v165",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v165",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v161",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v165"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All forty-seven preserved HOST_I failures include the consumed V164 MarkupSafe provenance "
        "mismatch; every receipt is permanently consumed and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V164 Intel receipt is consumed. A future Product V165 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V56 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V164 failure preserves SOURCE_ARTIFACT_SIZE_MISMATCH, the exact MarkupSafe provenance "
        "source and object IDs, 9208 expected bytes and SHA-256 826b5d3d, and 9209 received bytes "
        "and SHA-256 43f66187, "
        "direct exit status and timestamps, the empty response set and CAS, network start, receipt "
        "consumption, and no retry or AMD capture."
    ))
    task["evidence_requirements"] = requirements
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    for path in (
        FAILURE_PATH, DIAGNOSTIC_PATH, NATIVE_AUTHORITY_PATH, NATIVE_RENDERER_PATH,
        NATIVE_TEST_PATH, PRODUCER_PATH, PRODUCER_TEST_PATH, RECIPE_PATH, REGISTRY_PATH,
        KIT_LAUNCHER_PATH, KIT_LAUNCHER_TEST_PATH, RUNNER_PATH, RUNNER_TEST_PATH,
    ):
        marker = "G:" + path
        if marker not in detail["files"]:
            detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume the exact Native V56 recipe V42, command registry V41, and destination set. Preserve "
        "all forty-seven consumed HOST_I attempts. Treat the exact V164 MarkupSafe provenance size-and-digest "
        "mismatch as immutable repair input only. Change only the existing MarkupSafe provenance object's "
        "byte count from 9208 to 9209 and SHA-256 from 826b5d3d to 43f66187. Keep the source ID, object ID, "
        "origin, path, signer identity, authentication profile, network policy, redirects, and payload "
        "validation unchanged. Preserve Native V55 and "
        "all earlier historical replays. Build every successor kit with the repository-owned V56 launcher "
        "renderer and verify its exact bytes before receipt issuance. The current task permits no capture. "
        "A future task needs separate authority and one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. "
        "Do not change any object except AUTH-MARKUPSAFE-3_0_3-PROVENANCE. Do not weaken or bypass PEP 740 "
        "DSSE, Rekor, Fulcio, or certificate-transparency validation. Do not change Native V55 network, "
        "redirect, signer, authentication-profile, or payload-validation authority. "
        "Do not use a fixture, proxy, credential, repository mount, ambient trust root, or retry. Do not "
        "start AMD before Intel succeeds. Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V56 launcher, uses the V56 "
        "Intel root accepted by the active runner, and binds a fresh receipt. The MarkupSafe provenance object "
        "must match 9209 bytes and SHA-256 43f66187 and then pass the unchanged full PEP 740 validation. "
        "Native V55 remains historical. The V164 "
        "failure remains sealed and every negative remains fail closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V164 "
        "MarkupSafe provenance artifact-size-and-digest mismatch consumed its receipt; the current task allowance is exhausted; "
        "any future Product V165 Intel capture requires separate authority and one fresh "
        "independently verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V56 renderer "
        "and select only the exact active V56 site output root; the receipt must bind recipe V42, "
        "registry V41, and the V56 destination set"
    )
    if "markupsafe-provenance-artifact-authority-stale" not in capability["invalidation"]:
        capability["invalidation"].append("markupsafe-provenance-artifact-authority-stale")


def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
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
        "generation": "product-orchestration-v165",
        "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _invalidated_phases(
    nodes: list[dict[str, Any]], edges: list[dict[str, Any]], order: list[str]
) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS:
        invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "NATIVE_SOURCE_CAPTURE_MARKUPSAFE_PROVENANCE_ARTIFACT_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V164_MARKUPSAFE_PROVENANCE_BYTES_AND_DIGEST_AUTHORITY_STALE",
        "observed_failure_codes": ["SOURCE_ARTIFACT_SIZE_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": CAPTURE_ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "SOURCE_ARTIFACT_SIZE_MISMATCH",
        "latest_failed_attempt_analysis": "MARKUPSAFE_PROVENANCE_ARTIFACT_SIZE_AND_DIGEST_AUTHORITY_STALE",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "RESPONSE_BODY_RECEIVED_SIZE_REJECTED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "MARKUPSAFE_PROVENANCE_SOURCE_OBJECT_EXPECTED_AND_RECEIVED_BYTES_AND_DIGESTS_BOUND",
        "latest_failed_attempt_source_archive_state": "MARKUPSAFE_PROVENANCE_RECEIVED_9209_SHA256_43F66187",
        "failed_attempt_receipt_state": "ALL_FORTY_SEVEN_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:downloadExpected"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V164_SOURCE_COMMIT,
        "predecessor_authority_sha256": V164_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "BIND_EXACT_MARKUPSAFE_PROVENANCE_BYTES_AND_DIGEST_ONLY",
        "producer_change": "ADVANCE_NATIVE_V55_TO_V56_MARKUPSAFE_PROVENANCE_AUTHORITY_SUCCESSOR",
        "recipe_change": "MARKUPSAFE_PROVENANCE_9208_826B_TO_9209_43F6_RECIPE_V41_TO_V42_REGISTRY_V40_TO_V41",
        "producer_acceptance_change": "NONE_KEEP_PEP740_DSSE_REKOR_FULCIO_CT_FAIL_CLOSED_VALIDATION",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V56_ACTIVE_WITH_V55_AND_EARLIER_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "exact_v164_markup_safe_provenance_size_and_digest_mismatch_preserved",
            "receipt_consumed_after_network_start",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "markup_safe_provenance_source_id_binding",
            "markup_safe_provenance_object_id_binding",
            "markup_safe_provenance_expected_bytes_binding",
            "markup_safe_provenance_received_bytes_binding",
            "expected_markup_safe_provenance_sha256_826b_binding",
            "received_markup_safe_provenance_sha256_43f6_binding",
            "markupsafe_provenance_bytes_9209_authority",
            "markupsafe_provenance_sha256_43f6_authority",
            "unchanged_pep740_dsse_rekor_fulcio_ct_validation",
            "no_source_url_recorded",
            "no_query_value_recorded",
            "no_payload_byte_recorded",
            "all_other_v55_acquisition_and_acceptance_unchanged",
            "historical_v55_and_earlier_replay",
            "single_markupsafe_provenance_object_recipe_successor",
            "no_current_task_capture",
            "transition_waiting_external_capability",
        ],
        "repair_row_count": len(REPAIR_ROWS),
        "repair_row_set_sha256": _repair_rows_digest(),
        "waiting_external_capability_ids": [CAPABILITY_ID],
        "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
        "invalidated_phase_ids": invalidated,
        "invalidated_phase_count": len(invalidated),
    }


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    generation = _replace(copy.deepcopy(load_v164_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V165 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v166",
        "generation": "product-orchestration-v165",
        "phase_nodes": nodes,
        "phase_edges": edges,
        "phase_topological_order": order,
        "phase_node_count": len(nodes),
        "phase_edge_count": len(edges),
        "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(root, invalidated),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100",
        "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": list(SOURCE_PHASE_IDS),
        "authority_repair_waiting_external_capability_ids": [CAPABILITY_ID],
        "authority_repair_consumed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "authority_repair_fresh_receipt_required": True,
        "authority_repair_current_task_capture_authorized": False,
        "authority_repair_future_separate_authority_required": True,
        "predecessor_authority_sha256": V164_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V165_CACHE, _V165_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V165_CACHE is None or _V165_CACHE_ROOT != root:
        _V165_CACHE, _V165_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V165_CACHE)


def load_generation(root: Path) -> dict[str, Any]:
    manifest = json.loads((root / ACTIVE_POINTER).read_bytes())
    return {
        "generation": manifest["generation"],
        "task_graph": json.loads((root / OUTPUT_ORDER[0]).read_bytes()),
        "task_io": json.loads((root / OUTPUT_ORDER[1]).read_bytes()),
        "capabilities": json.loads((root / OUTPUT_ORDER[2]).read_bytes()),
        "evidence": json.loads((root / OUTPUT_ORDER[3]).read_bytes()),
        "proof_modules": json.loads((root / OUTPUT_ORDER[4]).read_bytes()),
        "proof_cases": json.loads((root / OUTPUT_ORDER[5]).read_bytes()),
        "invalidation": json.loads((root / OUTPUT_ORDER[6]).read_bytes()),
        "coverage": json.loads((root / OUTPUT_ORDER[7]).read_bytes()),
        "local_output_catalog": json.loads((root / OUTPUT_ORDER[8]).read_bytes()),
        "scoped_proof_cases": json.loads((root / SCOPED_PROOF_CASES_PATH).read_bytes()),
        "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"],
        "promotion_policy": manifest["promotion_policy"],
    }


def _validate_proof_closure(root: Path, generation: dict[str, Any]) -> None:
    issues = _BASE._selector_identity_issues(generation)
    if issues:
        raise ValidationFailure("V165 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V165 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V165 {key} digest closure drift")
    predecessor = load_v164_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V165 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v164_snapshot(root)
    if generation.get("generation") != "product-orchestration-v165":
        raise ValidationFailure("V165 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V165 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V165 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v165"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V165 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V165 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"]["invalidated_phase_ids"]
    return {
        "ready_phase_count": 0,
        "next_ready_phase": NEXT_READY_PHASE,
        "repository_local_phase_ids": [],
        "waiting_external_capability_ids": [CAPABILITY_ID],
        "proof_ref_mismatch_count": 0,
        "selector_identity_mismatch_count": 0,
        "expanded_proof_case_count": generation["proof_cases"]["expanded_case_count"],
        "repair_row_count": len(REPAIR_ROWS),
        "invalidated_phase_count": len(invalidated),
        "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS),
        "external_publication_authorized": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V165 MarkupSafe provenance authority repair\n\n"
        "V165 preserves immutable V164 and all forty-seven consumed HOST_I attempts. The V164 capture "
        "failed closed on the MarkupSafe provenance object with SOURCE_ARTIFACT_SIZE_MISMATCH after "
        "network start. Its empty response set and CAS are sealed. The failure emitted the public source "
        "and object IDs, 9208 expected bytes and SHA-256 826b5d3d, and 9209 received bytes and SHA-256 "
        "43f66187. V165 advances Native V55 to V56, recipe V41 to V42, registry V40 to V41, and "
        "the output roots. It changes only the existing MarkupSafe provenance object byte count and digest. "
        "The source, URL, network, redirect, signer, authentication profile, and payload validation stay "
        "unchanged. The next capture must still pass the full PEP 740 DSSE, Rekor, Fulcio, and certificate-"
        "transparency validation. Native "
        "V55 stays historical. A future capture needs separate Product V165 authority and one fresh receipt. "
        "AMD waits for Intel success. No publication is authorized.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root)
    validate_generation(root, generation)
    values: dict[str, bytes] = {}
    keys = (
        "task_graph", "task_io", "capabilities", "evidence", "proof_modules",
        "proof_cases", "invalidation", "coverage", "local_output_catalog",
    )
    for index, key in enumerate(keys):
        values[OUTPUT_ORDER[index]] = _json_bytes(generation[key], canonical=True)
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v165",
        "generation": "product-orchestration-v165",
        "active_pointer": ACTIVE_POINTER,
        "entries": [
            {
                "path": path,
                "kind": "FILE",
                "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v161",
        "generation": "product-orchestration-v165",
        "rows": output_rows,
        "row_count": len(output_rows),
    }, canonical=True)
    values[OUTPUT_ORDER[12]] = _appendix().encode()
    values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"], canonical=True)
    source_rows = [
        {
            "path": path,
            "bytes_u64": str((root / path).stat().st_size),
            "sha256": _digest(root / path),
        }
        for path in SOURCE_PATHS
    ]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [
        {"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()}
        for path in closure_paths
    ]
    values[OUTPUT_ORDER[11]] = _json_bytes({
        "schema": "tetra.v1.roadmap.generation-closure.v160",
        "generation": "product-orchestration-v165",
        "members": closure_members,
        "member_count": len(closure_members),
        "source_rows": source_rows,
        "source_row_count": len(source_rows),
    }, canonical=True)
    content_rows = [
        {"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()}
        for path in OUTPUT_ORDER[:-1]
    ]
    generation_digest = hashlib.sha256(
        b"tetra-product-orchestration-v165\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v165",
        "manifest_version": 165,
        "generation": "product-orchestration-v165",
        "active": True,
        "predecessor": {"path": V164_POINTER, "sha256": V164_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V165 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V165 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V165 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V165 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V165 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v165-stage-", dir=root))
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
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("published V165 member differs: " + ", ".join(stale))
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
    parser = argparse.ArgumentParser(description=__doc__)
    modes = parser.add_mutually_exclusive_group()
    modes.add_argument("--check", action="store_true")
    modes.add_argument("--write", action="store_true")
    modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try:
        result = write_contract_sources(ROOT) if options.write_contracts else run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v165: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
