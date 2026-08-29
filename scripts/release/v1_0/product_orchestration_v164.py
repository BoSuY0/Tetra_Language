#!/usr/bin/env python3
"""Render Product V164 with the Native V55 received-digest diagnostic."""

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
    """The V164 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V163_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v163.py"
V163_POINTER = "docs/contracts/release/v1-authority-manifest.v163.json"
V163_POINTER_SHA256 = "eb4ee1326b64dde971ce8518d50e08cac6fb1d8b9d5dcc7fabf5d5220049224e"
V163_SOURCE_COMMIT = "22b90e0a65988a12c8e4ff1e06953c9126aa8fd6"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_artifact_size_digest_diagnostic_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v55.md"
NATIVE_AUTHORITY_SHA256 = "f2b6c691910226d38eccb0a5baf4c8778ca0a2773df21f00ff84175a3c188927"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v54/failed-attempts/"
    "HOST_I-V163-4d2d6e58-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v54/diagnostics/"
    "source-artifact-digest-diagnostic-v164.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v55.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v55_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v55_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v55_artifact_size_digest_diagnostic_authority_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v55/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v55/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v41.json"
RECIPE_SHA256 = "01143b6bfa1644d03835b48b1d51d518499f6066f1acca9748378666a4d489b9"
RECIPE_ID = "8afd8426659a4b85a6fba9779f2d7ff04625230f3d1dc3eed40d373d003018e9"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v40.json"
REGISTRY_SHA256 = "9cc1cede8afe902a74a4ce4d7a75bbd7126ca98a40e3eecdb72d15f0e082da66"
REGISTRY_ID = "db870389b2c04153bc16dfa2f518a800da1548568b32f0582a6fc8451513242e"
DESTINATION_SET_SHA256 = "047e0353979b5efc2921d4846b5a15f25b0659c20c85dfab2086f1a06c489cfa"
ATTEMPT_ID = "HOST_I-V163-ATTEMPT-701b4cfe-4f8f-4d01-a7f8-cbc82eea7111"
CAPTURE_ATTEMPT_ID = "4d2d6e588a6bd9eb9a6e0bd5907a44aeb614a7d48b3ad0f3f5a70e62aa50b2cf"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v164"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v164"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V163 = _load_module(V163_MODULE_PATH, "tetra_product_orchestration_v163_for_v164")
_BASE = _V163._BASE
_PHASE_PROJECTION = _V163._PHASE_PROJECTION
_DESCENDANTS = _V163._DESCENDANTS
V163_OUTPUT_ORDER = _V163.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V163.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v164.json",
    "docs/contracts/release/v1-roadmap-task-io.v164.json",
    "docs/contracts/release/v1-external-capabilities.v160.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v160.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v164.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v164.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v165.json",
    "docs/contracts/release/v1-roadmap-coverage.v164.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v160.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v164.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v160.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v159.json",
    "docs/plans/2026-08-29-tetra-v1-product-orchestration-v164-"
    "native-source-capture-artifact-size-digest-diagnostic-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v164.json",
    "docs/contracts/release/v1-authority-manifest.v164.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V164_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v164_native_source_capture_artifact_size_digest_diagnostic_"
    "authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V163.SOURCE_PATHS,
    V163_POINTER,
    "scripts/release/v1_0/product_orchestration_v164.py",
    "scripts/release/v1_0/validate-v1-roadmap-v164.py",
    V164_TEST_PATH,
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
    "docs/contracts/release/native-bootstrap-recipe.v41.schema.json",
    "docs/contracts/release/native-command-source-registry.v40.schema.json",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
))))
_PATH_REPLACEMENTS = dict(zip(V163_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V163_RECEIPT_CONSUMED", "V164_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V54_FAILURE_RECEIPT_ONLY", "V55_NEW_WRITE_ONLY"),
    (TASK_ID, "latest_capture_failure_class", "MARKUPSAFE_PROVENANCE_SIZE_OBSERVED_DIGEST_UNKNOWN", "SANITIZED_RECEIVED_DIGEST_DIAGNOSTIC_SUCCESSOR"),
    (TASK_ID, "network_state", "STARTED_RESPONSE_BODY_SIZE_REJECTED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "producer_diagnostic", "PUBLIC_IDS_AND_INTEGER_BYTE_COUNTS", "ADD_RECEIVED_SHA256"),
    (TASK_ID, "recipe_registry_destination", "V54_RECIPE_V40_REGISTRY_V39", "V55_RECIPE_V41_REGISTRY_V40"),
    (TASK_ID, "source_and_acceptance_authority", "V54_EXACT_FAIL_CLOSED_AUTHORITY", "PRESERVED_IN_V55"),
)))
JOURNAL = ".product-orchestration-v164-transaction.json"
_V163_CACHE: dict[str, Any] | None = None
_V163_CACHE_ROOT: Path | None = None
_V164_CACHE: dict[str, Any] | None = None
_V164_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V163._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v164-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V164 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V164 source path is invalid: {path}")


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
        ("product-orchestration-v163", "product-orchestration-v164"),
        ("tetra.v1.roadmap.task-graph.v163", "tetra.v1.roadmap.task-graph.v164"),
        ("tetra.v1.roadmap.task-io.v163", "tetra.v1.roadmap.task-io.v164"),
        ("tetra.v1.external-capabilities.v159", "tetra.v1.external-capabilities.v160"),
        ("tetra.v1.roadmap.evidence-contracts.v159", "tetra.v1.roadmap.evidence-contracts.v160"),
        ("tetra.v1.roadmap.proof-registry.v163", "tetra.v1.roadmap.proof-registry.v164"),
        ("tetra.v1.roadmap.proof-case-manifest.v163", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v163", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v164", "tetra.v1.roadmap.invalidation-dag.v165"),
        ("tetra.v1.roadmap.coverage.v163", "tetra.v1.roadmap.coverage.v164"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v159", "tetra.v1.roadmap.local-output-contract-catalog.v160"),
        ("tetra.v1.roadmap-authority-registry.v163", "tetra.v1.roadmap-authority-registry.v164"),
        ("tetra.v1.roadmap.output-content-registry.v159", "tetra.v1.roadmap.output-content-registry.v160"),
        ("tetra.v1.roadmap.generation-closure.v158", "tetra.v1.roadmap.generation-closure.v159"),
        ("tetra.v1.authority-manifest.v163", "tetra.v1.authority-manifest.v164"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v163_snapshot(root: Path) -> None:
    global _V163_CACHE, _V163_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V163_POINTER) != V163_POINTER_SHA256:
        raise ValidationFailure("immutable Product V163 predecessor drift")
    if _V163_CACHE is None or _V163_CACHE_ROOT != root:
        manifest = json.loads((root / V163_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v163"
            or manifest.get("manifest_version") != 163
            or manifest.get("content_row_count") != len(V163_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V163 manifest shape drift")
        expected_paths = list(V163_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V163 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V163 content drift: {row['path']}")
        generation = _V163.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V163 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V163 proof closure drift")
        _V163_CACHE, _V163_CACHE_ROOT = generation, root


def load_v163_generation(root: Path) -> dict[str, Any]:
    validate_v163_snapshot(root)
    if _V163_CACHE is None:
        raise ValidationFailure("validated Product V163 predecessor is absent")
    return copy.deepcopy(_V163_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-artifact-size-digest-diagnostic-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-ARTIFACT-SIZE-DIGEST-DIAGNOSTIC-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V163_POINTER}",
        f"predecessor_sha256={V163_POINTER_SHA256}",
        f"predecessor_source_commit={V163_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        f"latest_failed_capture_attempt={CAPTURE_ATTEMPT_ID}",
        "latest_failed_attempt_class=SOURCE_ARTIFACT_SIZE_MISMATCH",
        "latest_failed_attempt_analysis=MARKUPSAFE_PROVENANCE_ARTIFACT_SIZE_AUTHORITY_STALE_RECEIVED_DIGEST_UNKNOWN",
        "latest_failed_attempt_network=STARTED_RESPONSE_BODY_SIZE_REJECTED",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS",
        "latest_failed_attempt_source_id=SL-MARKUPSAFE-3_0_3",
        "latest_failed_attempt_object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE",
        "latest_failed_attempt_expected_bytes=9208",
        "latest_failed_attempt_received_bytes=9209",
        "latest_failed_attempt_received_sha256=NOT_EMITTED",
        f"latest_failed_attempt_evidence={FAILURE_PATH}",
        f"latest_failed_attempt_evidence_sha256={_digest(ROOT / FAILURE_PATH)}",
        f"repair_diagnostic={DIAGNOSTIC_PATH}",
        f"repair_diagnostic_sha256={_digest(ROOT / DIAGNOSTIC_PATH)}",
        "repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY",
        f"native_authority={NATIVE_AUTHORITY_PATH}",
        f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        f"capture_producer={PRODUCER_PATH}",
        f"capture_producer_sha256={_digest(ROOT / PRODUCER_PATH)}",
        "capture_diagnostic_change=ADD_SANITIZED_RECEIVED_SHA256_TO_EXISTING_PUBLIC_IDS_AND_INTEGER_COUNTS",
        "capture_acceptance_change=NONE_KEEP_V54_EXACT_FAIL_CLOSED_VALIDATION",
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
        "native_authority_change=V55_RECEIVED_DIGEST_DIAGNOSTIC_ONLY",
        "recipe_registry_destination_change=V54_V40_V39_TO_V55_V41_V40",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V164_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture artifact-size digest diagnostic authority successor\n\n"
        "Product V164 preserves immutable Product V163 and all forty-six consumed "
        "HOST_I attempts. The V163 capture passed the exact V54 acquisition and response-override "
        "authority, then failed closed on the MarkupSafe provenance object with "
        "SOURCE_ARTIFACT_SIZE_MISMATCH after the network started. The response set and CAS stayed "
        "empty. The sealed failure identifies source SL-MARKUPSAFE-3_0_3, object "
        "AUTH-MARKUPSAFE-3_0_3-PROVENANCE, 9208 expected bytes, and 9209 received bytes. It does "
        "not emit the received SHA-256 needed to distinguish a one-byte upstream change from an "
        "unsafe or unrelated payload. "
        "The V163 capability receipt is permanently consumed. No retry is permitted.\n\n"
        "The evidence is not sufficient for a safe MarkupSafe provenance byte-and-digest authority "
        "repair. Product V164 therefore changes only the fail-closed diagnostic. Native V55 adds the "
        "already-computed received SHA-256 to the existing public source ID, public object ID, expected "
        "byte count, and received byte count in the stage-reader size mismatch. It does not record a "
        "source URL, query value, credential, or payload byte. Native "
        "V54 stays immutable and historical. Recipe V41 and registry V40 preserve every V54 source, "
        "redirect, acceptance, payload, and authentication tuple. Every mutation remains fail closed. "
        "A future Intel attempt "
        "needs separate Product V164 authority and one fresh independently verified "
        "non-fixture receipt. AMD still waits for Intel success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V164 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V164 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or failure.get("authority_generation") != "product-orchestration-v163"
        or failure.get("source_commit") != V163_SOURCE_COMMIT
        or failure.get("authority_manifest_sha256") != V163_POINTER_SHA256
        or failure.get("failure_class") != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or failure.get("analyzed_failure_kind")
        != "MARKUPSAFE_PROVENANCE_ARTIFACT_SIZE_AUTHORITY_STALE"
        or failure.get("failure_message")
        != (
            "SOURCE_ARTIFACT_SIZE_MISMATCH: source artifact size mismatch: "
            "source_id=SL-MARKUPSAFE-3_0_3 "
            "object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE "
            "expected_bytes=9208 received_bytes=9209"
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
        or failure.get("received_artifact_bytes") != 9209
        or failure.get("source_id_observed") is not True
        or failure.get("object_id_observed") is not True
        or failure.get("expected_artifact_bytes_observed") is not True
        or failure.get("received_artifact_bytes_observed") is not True
        or failure.get("source_url_observed") is not False
        or failure.get("query_values_recorded") is not False
        or failure.get("payload_bytes_recorded") is not False
        or failure.get("response_body_received_inferred_from_failure_class") is not True
        or failure.get("transport_connection_established_inferred_from_failure_class") is not True
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V163 artifact-size failed-attempt evidence drift")
    observed = diagnostic.get("observed_failure", {})
    root_cause = diagnostic.get("root_cause", {})
    successor = diagnostic.get("selected_successor", {})
    if (
        diagnostic.get("schema")
        != "tetra.v1.native-source-capture-artifact-size-digest-diagnosis.v1"
        or observed.get("capture_attempt_id") != failure.get("capture_attempt_id")
        or observed.get("failure_class") != failure.get("failure_class")
        or observed.get("failure_message") != failure.get("failure_message")
        or observed.get("source_id") != failure.get("source_id")
        or observed.get("object_id") != failure.get("object_id")
        or observed.get("expected_artifact_bytes") != failure.get("expected_artifact_bytes")
        or observed.get("received_artifact_bytes") != failure.get("received_artifact_bytes")
        or observed.get("received_artifact_sha256_observed") is not False
        or root_cause.get("confirmed")
        != "NATIVE_V54_SIZE_MISMATCH_DIAGNOSTIC_OMITS_RECEIVED_SHA256_REQUIRED_FOR_SAFE_MARKUPSAFE_PROVENANCE_AUTHORITY_REPAIR"
        or root_cause.get("safety_boundary")
        != "ADD_ONLY_RECEIVED_SHA256_TO_THE_EXISTING_PUBLIC_ID_AND_INTEGER_COUNT_DIAGNOSTIC_WITHOUT_URL_QUERY_CREDENTIAL_OR_PAYLOAD_BYTES"
        or successor.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V55"
        or successor.get("implementation")
        != "ADD_SANITIZED_RECEIVED_SHA256_TO_STAGE_READER_SIZE_MISMATCH"
        or successor.get("acceptance_change")
        != "NONE_KEEP_V54_EXACT_FAIL_CLOSED_VALIDATION"
        or successor.get("network_or_payload_authority_changed") is not False
        or successor.get("source_urls_recorded") is not False
        or successor.get("query_values_recorded") is not False
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V164 artifact-size mismatch diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v55_for_v164")
    rendered = launcher.render_run_site().decode()
    rendered_package = launcher.render_package_evidence().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or INTEL_OUTPUT not in rendered_package or AMD_OUTPUT not in rendered_package
        or "tetra-v164-$site-evidence.tar.gz" not in rendered_package
        or "native-toolchain-v54/source-intel" in rendered
        or "native-toolchain-v54/source-amd" in rendered
        or "native-toolchain-v54/" in rendered_package
    ):
        raise ValidationFailure("V164 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    renderer = (root / NATIVE_RENDERER_PATH).read_text()
    if (
        'decisionID             = "TD-010F-A8-PRODUCT-CAPSULE-V55"' not in producer
        or "contract.ValidateExecutableRecipeV41" not in producer
        or "contract.ValidateExecutableRecipeV40" not in producer
        or "authorityDecisionID == decisionID || authorityDecisionID == v54DecisionID" not in producer
        or "source artifact size mismatch: source_id=%s object_id=%s expected_bytes=%d received_bytes=%d received_sha256=%s" not in producer
        or "sourceID, objectIDValue, expectedBytes, written, digest" not in producer
    ):
        raise ValidationFailure("V164 artifact-size diagnostic producer drift")
    if (
        'DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V55"' not in renderer
        or 'PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V54"' not in renderer
        or "native-bootstrap-recipe.v41" not in renderer
        or "native-command-source-registry.v40" not in renderer
    ):
        raise ValidationFailure("V164 Native V55 renderer drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V164 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V164 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V164 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v164"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V55",
        "integration_state": "ACTIVE_V55_ARTIFACT_SIZE_RECEIVED_DIGEST_DIAGNOSTIC",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v164",
        "task_io": "tetra.v1.roadmap.task-io.v164",
        "capabilities": "tetra.v1.external-capabilities.v160",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v160",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v164",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v164",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v160",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v164"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All forty-six preserved HOST_I failures include the consumed V163 MarkupSafe provenance "
        "mismatch; every receipt is permanently consumed and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V163 Intel receipt is consumed. A future Product V164 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V55 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V163 failure preserves SOURCE_ARTIFACT_SIZE_MISMATCH, the exact MarkupSafe provenance "
        "source and object IDs, 9208 expected bytes, 9209 received bytes, "
        "direct exit status and timestamps, the empty response set and CAS, network start, receipt "
        "consumption, and no retry or AMD capture. It also preserves that the received SHA-256 was "
        "not emitted."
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
        "Consume the exact Native V55 recipe V41, command registry V40, and destination set without "
        "changing any V54 acquisition, redirect, acceptance, payload, or authentication tuple. Preserve "
        "all forty-six consumed HOST_I attempts. Treat the exact V163 MarkupSafe provenance size "
        "mismatch as immutable repair input only. Add only the already-computed received SHA-256 to the "
        "existing public recipe source ID, public authentication object ID, expected byte count, and "
        "received byte count in the fail-closed stage-reader diagnostic. "
        "Do not record source URLs, query values, credentials, or payload bytes. Preserve Native V54 and "
        "all earlier historical replays. Build every successor kit with the repository-owned V55 launcher "
        "renderer and verify its exact bytes before receipt issuance. The current task permits no capture. "
        "A future task needs separate authority and one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. "
        "Do not guess MarkupSafe provenance byte or digest authority without the received SHA-256. Do not change "
        "Native V54 acquisition, redirect, acceptance, payload validation, network, source, hash, or "
        "authentication authority. Do not record a source URL, query value, credential, or payload byte. "
        "Do not use a fixture, proxy, credential, repository mount, ambient trust root, or retry. Do not "
        "start AMD before Intel succeeds. Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V55 launcher, uses the V55 "
        "Intel root accepted by the active runner, and binds a fresh receipt. A stage-reader size mismatch "
        "binds the public source ID, public object ID, expected byte count, received byte count, and received "
        "SHA-256 without "
        "a source URL, query value, credential, or payload byte. Native V54 remains historical. The V163 "
        "failure remains sealed and every negative remains fail closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V163 "
        "MarkupSafe provenance artifact-size mismatch consumed its receipt; the current task allowance is exhausted; "
        "any future Product V164 Intel capture requires separate authority and one fresh "
        "independently verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V55 renderer "
        "and select only the exact active V55 site output root; the receipt must bind recipe V41, "
        "registry V40, and the V55 destination set"
    )
    if "artifact-size-received-digest-diagnostic-absent" not in capability["invalidation"]:
        capability["invalidation"].append("artifact-size-received-digest-diagnostic-absent")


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
        "generation": "product-orchestration-v164",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V163_MARKUPSAFE_PROVENANCE_RECEIVED_DIGEST_ABSENT",
        "observed_failure_codes": ["SOURCE_ARTIFACT_SIZE_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": CAPTURE_ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "SOURCE_ARTIFACT_SIZE_MISMATCH",
        "latest_failed_attempt_analysis": "MARKUPSAFE_PROVENANCE_ARTIFACT_SIZE_AUTHORITY_STALE_RECEIVED_DIGEST_UNKNOWN",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "RESPONSE_BODY_RECEIVED_SIZE_REJECTED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "MARKUPSAFE_PROVENANCE_SOURCE_OBJECT_EXPECTED_AND_RECEIVED_BYTES_EMITTED",
        "latest_failed_attempt_source_archive_state": "RESPONSE_BODY_RECEIVED_DIGEST_UNKNOWN",
        "failed_attempt_receipt_state": "ALL_FORTY_SIX_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:downloadExpected"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V163_SOURCE_COMMIT,
        "predecessor_authority_sha256": V163_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "ADD_SANITIZED_RECEIVED_SHA256_TO_STAGE_READER_SIZE_MISMATCH_ONLY",
        "producer_change": "ADVANCE_NATIVE_V54_TO_V55_ARTIFACT_SIZE_DIGEST_DIAGNOSTIC_SUCCESSOR",
        "recipe_change": "UNCHANGED_SOURCE_ROWS_RECIPE_V40_TO_V41_REGISTRY_V39_TO_V40",
        "producer_acceptance_change": "NONE_KEEP_V54_EXACT_FAIL_CLOSED_VALIDATION",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V55_ACTIVE_WITH_V54_AND_EARLIER_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "exact_v163_markup_safe_provenance_size_mismatch_preserved",
            "receipt_consumed_after_network_start",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "markup_safe_provenance_source_id_binding",
            "markup_safe_provenance_object_id_binding",
            "markup_safe_provenance_expected_bytes_binding",
            "markup_safe_provenance_received_bytes_binding",
            "missing_received_sha256_binding",
            "received_sha256_diagnostic",
            "no_source_url_recorded",
            "no_query_value_recorded",
            "no_payload_byte_recorded",
            "unchanged_v54_acquisition_and_acceptance",
            "historical_v54_and_earlier_replay",
            "unchanged_source_rows_recipe_and_registry_successor",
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
    generation = _replace(copy.deepcopy(load_v163_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V164 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v165",
        "generation": "product-orchestration-v164",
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
        "predecessor_authority_sha256": V163_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V164_CACHE, _V164_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V164_CACHE is None or _V164_CACHE_ROOT != root:
        _V164_CACHE, _V164_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V164_CACHE)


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
        raise ValidationFailure("V164 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V164 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V164 {key} digest closure drift")
    predecessor = load_v163_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V164 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v163_snapshot(root)
    if generation.get("generation") != "product-orchestration-v164":
        raise ValidationFailure("V164 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V164 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V164 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v164"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V164 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V164 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V164 artifact-size digest diagnostic\n\n"
        "V164 preserves immutable V163 and all forty-six consumed HOST_I attempts. The V163 capture "
        "failed closed on the MarkupSafe provenance object with SOURCE_ARTIFACT_SIZE_MISMATCH after "
        "network start. Its empty response set and CAS are sealed. The failure emitted the public source "
        "and object IDs, 9208 expected bytes, and 9209 received bytes, but not the received SHA-256. "
        "V164 advances Native V54 to V55, recipe V40 to V41, registry V39 to V40, and "
        "the output roots. It changes only the fail-closed diagnostic. Every acquisition, redirect, "
        "acceptance, payload, and authentication tuple stays unchanged. V55 adds only the already-computed "
        "received SHA-256 to the existing public IDs and integer byte counts. It records no URL, query "
        "value, credential, or payload byte. Native "
        "V54 stays historical. A future capture needs separate Product V164 authority and one fresh receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v164",
        "generation": "product-orchestration-v164",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v160",
        "generation": "product-orchestration-v164",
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
        "schema": "tetra.v1.roadmap.generation-closure.v159",
        "generation": "product-orchestration-v164",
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
        b"tetra-product-orchestration-v164\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v164",
        "manifest_version": 164,
        "generation": "product-orchestration-v164",
        "active": True,
        "predecessor": {"path": V163_POINTER, "sha256": V163_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V164 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V164 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V164 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V164 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V164 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v164-stage-", dir=root))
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
            raise ValidationFailure("published V164 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v164: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
