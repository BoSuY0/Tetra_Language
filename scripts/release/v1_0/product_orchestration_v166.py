#!/usr/bin/env python3
"""Render Product V166 with the Native V57 bounded cryptographic MarkupSafe repair."""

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
    """The V166 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V165_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v165.py"
V165_POINTER = "docs/contracts/release/v1-authority-manifest.v165.json"
V165_POINTER_SHA256 = "434d2a23e246b9479f1c869eb7581d9ed82d733f5ad41913d5de16dd8989d77f"
V165_SOURCE_COMMIT = "a1afefd1437f98e10e44ace976cf173629845e5a"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_markupsafe_provenance_bounded_cryptographic_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v57.md"
NATIVE_AUTHORITY_SHA256 = "829c9fb7aad551186798d9302b8679fadfd28714cf53af8c2e4d47e1e570fd13"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v56/failed-attempts/"
    "HOST_I-V165-75892127-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v56/diagnostics/"
    "markupsafe-provenance-bounded-cryptographic-successor-v166.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v57.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v57_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v57_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v57_markupsafe_provenance_bounded_cryptographic_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v57/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v57/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v43.json"
RECIPE_SHA256 = "6b575fc236b48b48be951fe62fd49ab10ebf658acb36b15d3b0476d9b8b1e181"
RECIPE_ID = "dd388acaa826e9c04489eff6c8918436d32331263d3bbc41f4c5feffc6caac6d"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v42.json"
REGISTRY_SHA256 = "ac3ed0db8ec2df56fc762d6414252579e782a0403bf17650a921c5d5d1674bb1"
REGISTRY_ID = "d0c6bb05d45ef36c29a191ff7e6b217dabee4ea39cf86ba4ec4303c74ca0e861"
DESTINATION_SET_SHA256 = "12722eaf1473e231b3e955bff8434607e4d3019298827218bb2a0a7e7aa4458a"
ATTEMPT_ID = "HOST_I-V165-ATTEMPT-f681b9b7-a23d-4167-b093-c7da607903f0"
CAPTURE_ATTEMPT_ID = "75892127401a0027ac55e784c4413ca955a67650c38c8b77f5a68fce9c6d415c"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v166"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v166"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V165 = _load_module(V165_MODULE_PATH, "tetra_product_orchestration_v165_for_v166")
_BASE = _V165._BASE
_PHASE_PROJECTION = _V165._PHASE_PROJECTION
_DESCENDANTS = _V165._DESCENDANTS
V165_OUTPUT_ORDER = _V165.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V165.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v166.json",
    "docs/contracts/release/v1-roadmap-task-io.v166.json",
    "docs/contracts/release/v1-external-capabilities.v162.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v162.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v166.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v166.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v167.json",
    "docs/contracts/release/v1-roadmap-coverage.v166.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v162.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v166.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v162.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v161.json",
    "docs/plans/2026-08-29-tetra-v1-product-orchestration-v166-"
    "native-source-capture-markupsafe-provenance-bounded-cryptographic-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v166.json",
    "docs/contracts/release/v1-authority-manifest.v166.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V166_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v166_native_source_capture_markupsafe_provenance_bounded_"
    "cryptographic_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V165.SOURCE_PATHS,
    V165_POINTER,
    "scripts/release/v1_0/product_orchestration_v166.py",
    "scripts/release/v1_0/validate-v1-roadmap-v166.py",
    V166_TEST_PATH,
    SUCCESSOR_PATH,
    FAILURE_PATH,
    DIAGNOSTIC_PATH,
    KIT_LAUNCHER_PATH,
    KIT_LAUNCHER_TEST_PATH,
    NATIVE_AUTHORITY_PATH,
    NATIVE_RENDERER_PATH,
    NATIVE_TEST_PATH,
    PRODUCER_PATH,
    "tools/cmd/capture-native-bootstrap-sources/expansion.go",
    PRODUCER_TEST_PATH,
    RECIPE_PATH,
    REGISTRY_PATH,
    RUNNER_PATH,
    RUNNER_TEST_PATH,
    "docs/contracts/release/native-bootstrap-recipe.v43.schema.json",
    "docs/contracts/release/native-command-source-registry.v42.schema.json",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
))))
_PATH_REPLACEMENTS = dict(zip(V165_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V165_RECEIPT_CONSUMED", "V166_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V56_FAILURE_RECEIPT_ONLY", "V57_NEW_WRITE_ONLY"),
    (TASK_ID, "latest_capture_failure_class", "MARKUPSAFE_PROVENANCE_EXPECTED_PLUS_ONE_PREFIX_REJECTED", "BOUNDED_COMPLETE_RESPONSE_SUCCESSOR"),
    (TASK_ID, "network_state", "STARTED_RESPONSE_PREFIX_REJECTED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "provenance_acceptance", "UNSAFE_EXACT_WHOLE_OBJECT_REBINDING", "EXACT_STABLE_CORE_PLUS_CRYPTOGRAPHIC_DYNAMIC_INCLUSION_PROOF"),
    (TASK_ID, "recipe_registry_destination", "V56_RECIPE_V42_REGISTRY_V41", "V57_RECIPE_V43_REGISTRY_V42"),
    (TASK_ID, "source_and_network_authority", "MARKUPSAFE_SOURCE_AND_PYPI_ENDPOINT", "UNCHANGED"),
)))
JOURNAL = ".product-orchestration-v166-transaction.json"
_V165_CACHE: dict[str, Any] | None = None
_V165_CACHE_ROOT: Path | None = None
_V166_CACHE: dict[str, Any] | None = None
_V166_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V165._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v166-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V166 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V166 source path is invalid: {path}")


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
        ("product-orchestration-v165", "product-orchestration-v166"),
        ("tetra.v1.roadmap.task-graph.v165", "tetra.v1.roadmap.task-graph.v166"),
        ("tetra.v1.roadmap.task-io.v165", "tetra.v1.roadmap.task-io.v166"),
        ("tetra.v1.external-capabilities.v161", "tetra.v1.external-capabilities.v162"),
        ("tetra.v1.roadmap.evidence-contracts.v161", "tetra.v1.roadmap.evidence-contracts.v162"),
        ("tetra.v1.roadmap.proof-registry.v165", "tetra.v1.roadmap.proof-registry.v166"),
        ("tetra.v1.roadmap.proof-case-manifest.v165", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v165", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v166", "tetra.v1.roadmap.invalidation-dag.v167"),
        ("tetra.v1.roadmap.coverage.v165", "tetra.v1.roadmap.coverage.v166"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v161", "tetra.v1.roadmap.local-output-contract-catalog.v162"),
        ("tetra.v1.roadmap-authority-registry.v165", "tetra.v1.roadmap-authority-registry.v166"),
        ("tetra.v1.roadmap.output-content-registry.v161", "tetra.v1.roadmap.output-content-registry.v162"),
        ("tetra.v1.roadmap.generation-closure.v160", "tetra.v1.roadmap.generation-closure.v161"),
        ("tetra.v1.authority-manifest.v165", "tetra.v1.authority-manifest.v166"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v165_snapshot(root: Path) -> None:
    global _V165_CACHE, _V165_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V165_POINTER) != V165_POINTER_SHA256:
        raise ValidationFailure("immutable Product V165 predecessor drift")
    if _V165_CACHE is None or _V165_CACHE_ROOT != root:
        manifest = json.loads((root / V165_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v165"
            or manifest.get("manifest_version") != 165
            or manifest.get("content_row_count") != len(V165_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V165 manifest shape drift")
        expected_paths = list(V165_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V165 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V165 content drift: {row['path']}")
        generation = _V165.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V165 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V165 proof closure drift")
        _V165_CACHE, _V165_CACHE_ROOT = generation, root


def load_v165_generation(root: Path) -> dict[str, Any]:
    validate_v165_snapshot(root)
    if _V165_CACHE is None:
        raise ValidationFailure("validated Product V165 predecessor is absent")
    return copy.deepcopy(_V165_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-markupsafe-provenance-bounded-cryptographic-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-MARKUPSAFE-PROVENANCE-BOUNDED-CRYPTOGRAPHIC-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V165_POINTER}",
        f"predecessor_sha256={V165_POINTER_SHA256}",
        f"predecessor_source_commit={V165_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        f"latest_failed_capture_attempt={CAPTURE_ATTEMPT_ID}",
        "latest_failed_attempt_class=SOURCE_ARTIFACT_SIZE_MISMATCH",
        "latest_failed_attempt_analysis=EXPECTED_PLUS_ONE_DIAGNOSTIC_IS_A_LIMITED_PREFIX_NOT_A_COMPLETE_RESPONSE",
        "latest_failed_attempt_network=STARTED_RESPONSE_PREFIX_REJECTED",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS",
        "latest_failed_attempt_source_id=SL-MARKUPSAFE-3_0_3",
        "latest_failed_attempt_object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE",
        "latest_failed_attempt_expected_bytes=9209",
        "latest_failed_attempt_expected_sha256=43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315",
        "latest_failed_attempt_limited_prefix_bytes=9210",
        "latest_failed_attempt_limited_prefix_sha256=0ab9c9e2a6c31699ad6d3d910386fef9fae0eeff4e0b45a186e5e6407296f388",
        "complete_response_bytes=UNKNOWN",
        "complete_response_sha256=UNKNOWN",
        f"latest_failed_attempt_evidence={FAILURE_PATH}",
        f"latest_failed_attempt_evidence_sha256={_digest(ROOT / FAILURE_PATH)}",
        f"repair_diagnostic={DIAGNOSTIC_PATH}",
        f"repair_diagnostic_sha256={_digest(ROOT / DIAGNOSTIC_PATH)}",
        "repair_diagnostic_evidence_class=BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_DIAGNOSIS_ONLY",
        f"native_authority={NATIVE_AUTHORITY_PATH}",
        f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        f"capture_producer={PRODUCER_PATH}",
        f"capture_producer_sha256={_digest(ROOT / PRODUCER_PATH)}",
        "markupsafe_provenance_authority_change=EXACT_COMPLETE_OBJECT_TO_16_MIB_MAXIMUM_AND_EXACT_STABLE_CORE",
        "complete_response_capture=REQUIRED_AND_ACTUAL_BYTES_SHA256_RECORDED_IN_CAS_EVIDENCE",
        "stable_core_sha256=9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b",
        "stable_core_exclusion=ONLY_REKOR_INCLUSION_PROOF",
        "dynamic_inclusion_proof=REQUIRED_AND_CRYPTOGRAPHICALLY_VERIFIED",
        "capture_acceptance_change=EXACT_STABLE_CORE_PLUS_EXISTING_DSSE_REKOR_FULCIO_CT_SOURCE_SUBJECT_VALIDATION",
        "network_authority_change=NONE",
        "payload_authority_change=NONE_SOURCE_ARCHIVE_BYTES_AND_DIGEST_UNCHANGED",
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
        "native_authority_change=V57_BOUNDED_COMPLETE_PEP740_STABLE_CORE_PROFILE_ONLY",
        "recipe_registry_destination_change=V56_V42_V41_TO_V57_V43_V42",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V166_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture MarkupSafe provenance bounded cryptographic successor\n\n"
        "Product V166 preserves immutable Product V165 and all forty-eight consumed "
        "HOST_I attempts. The V165 capture failed closed on the MarkupSafe provenance object with "
        "SOURCE_ARTIFACT_SIZE_MISMATCH after the network started. The response set and CAS stayed "
        "empty. The sealed failure identifies source SL-MARKUPSAFE-3_0_3, object "
        "AUTH-MARKUPSAFE-3_0_3-PROVENANCE, 9209 expected bytes, and a 9210-byte diagnostic prefix "
        "with SHA-256 0ab9c9e2a6c31699ad6d3d910386fef9fae0eeff4e0b45a186e5e6407296f388. "
        "The reader captured only expected bytes plus one. The complete response byte count and digest "
        "are unknown, so exact rebinding to the diagnostic prefix is unsafe. "
        "The V165 capability receipt is permanently consumed. No retry is permitted.\n\n"
        "Native V57 captures the complete provenance response under a 16 MiB maximum and records its "
        "actual byte count and SHA-256 in CAS evidence. It requires the exact canonical stable-core SHA-256 "
        "9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b after removing only the "
        "dynamic Rekor inclusionProof. The inclusionProof remains mandatory and must pass the pinned Rekor "
        "checkpoint and inclusion-path checks. The full DSSE, signed Rekor entry, Fulcio chain, certificate "
        "transparency, publisher identity, and exact source subject checks remain mandatory. The source ID, "
        "object ID, PyPI origin and path, source archive bytes and digest, publisher, trust root, network, and "
        "redirect policies stay unchanged. Native V56 stays immutable and historical. Recipe V43 and registry "
        "V42 preserve every other V56 tuple. Every mismatch remains fail closed. A future Intel attempt "
        "needs separate Product V166 authority and one fresh independently verified "
        "non-fixture receipt. AMD still waits for Intel success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V166 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V166 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or failure.get("authority_generation") != "product-orchestration-v165"
        or failure.get("source_commit") != V165_SOURCE_COMMIT
        or failure.get("authority_manifest_sha256") != V165_POINTER_SHA256
        or failure.get("failure_class") != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or failure.get("analyzed_failure_kind")
        != "MARKUPSAFE_PROVENANCE_ARTIFACT_BYTES_AND_DIGEST_CHANGED_AGAIN_BETWEEN_AUTHORIZED_CAPTURES"
        or failure.get("failure_message")
        != (
            "SOURCE_ARTIFACT_SIZE_MISMATCH: source artifact size mismatch: "
            "source_id=SL-MARKUPSAFE-3_0_3 "
            "object_id=AUTH-MARKUPSAFE-3_0_3-PROVENANCE "
            "expected_bytes=9209 received_bytes=9210 "
            "received_sha256=0ab9c9e2a6c31699ad6d3d910386fef9fae0eeff4e0b45a186e5e6407296f388"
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
        or failure.get("expected_artifact_bytes") != 9209
        or failure.get("expected_artifact_sha256")
        != "43f66187fa869ff07def03bcb3745812d3139e4141a21a1f0908d7effc020315"
        or failure.get("received_artifact_bytes") != 9210
        or failure.get("received_artifact_sha256")
        != "0ab9c9e2a6c31699ad6d3d910386fef9fae0eeff4e0b45a186e5e6407296f388"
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
        raise ValidationFailure("V165 MarkupSafe provenance failed-attempt evidence drift")
    observed = diagnostic.get("observed_failures", {})
    root_cause = diagnostic.get("root_cause", {})
    successor = diagnostic.get("selected_successor", {})
    if (
        diagnostic.get("schema")
        != "tetra.v1.native-source-capture-markupsafe-provenance-bounded-cryptographic-successor-diagnosis.v1"
        or observed.get("whole_response_bytes_known") is not False
        or observed.get("whole_response_sha256_known") is not False
        or observed.get("v165", {}).get("expected_bytes") != 9209
        or observed.get("v165", {}).get("limited_prefix_bytes") != 9210
        or observed.get("v165", {}).get("limited_prefix_sha256")
        != failure.get("received_artifact_sha256")
        or observed.get("v165", {}).get("failure_evidence_sha256")
        != _digest(root / FAILURE_PATH)
        or root_cause.get("confirmed")
        != "STAGE_READER_HASHED_ONLY_EXPECTED_BYTES_PLUS_ONE_SO_BOTH_RECEIVED_DIGESTS_IDENTIFY_TRUNCATED_PREFIXES_NOT_COMPLETE_PROVENANCE_OBJECTS"
        or root_cause.get("exact_digest_rebinding_safe") is not False
        or root_cause.get("pep740_dynamic_field") != "REKOR_INCLUSION_PROOF"
        or root_cause.get("safety_boundary")
        != "CAPTURE_THE_COMPLETE_RESPONSE_UNDER_16_MIB_THEN_REQUIRE_EXACT_STABLE_CORE_PLUS_DSSE_REKOR_INCLUSION_CHECKPOINT_FULCIO_CT_AND_SOURCE_SUBJECT_VALIDATION"
        or successor.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V57"
        or successor.get("implementation")
        != "BOUNDED_COMPLETE_PEP740_CAPTURE_WITH_EXACT_STABLE_CORE_AND_CRYPTOGRAPHIC_DYNAMIC_INCLUSION_PROOF"
        or successor.get("maximum_provenance_bytes") != 16777216
        or successor.get("stable_core_sha256")
        != "9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b"
        or successor.get("source_identity_changed") is not False
        or successor.get("source_url_or_path_changed") is not False
        or successor.get("network_policy_changed") is not False
        or successor.get("source_archive_bytes_or_digest_changed") is not False
        or successor.get("authentication_profile_changed") is not True
        or successor.get("payload_validation_weakened") is not False
        or successor.get("new_capture_required") is not True
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V166 MarkupSafe provenance authority diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v57_for_v166")
    rendered = launcher.render_run_site().decode()
    rendered_package = launcher.render_package_evidence().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or INTEL_OUTPUT not in rendered_package or AMD_OUTPUT not in rendered_package
        or "tetra-v166-$site-evidence.tar.gz" not in rendered_package
        or "native-toolchain-v56/source-intel" in rendered
        or "native-toolchain-v56/source-amd" in rendered
        or "native-toolchain-v56/" in rendered_package
    ):
        raise ValidationFailure("V166 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    renderer = (root / NATIVE_RENDERER_PATH).read_text()
    verifier = (root / "tools/internal/nativebootstrapverify/verify.go").read_text()
    if (
        'decisionID             = "TD-010F-A8-PRODUCT-CAPSULE-V57"' not in producer
        or "contract.ValidateExecutableRecipeV43" not in producer
        or "contract.ValidateExecutableRecipeV42" not in producer
        or "stageReaderBounded" not in producer
        or "pep740StableCoreSHA256" not in producer
        or "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF" not in producer
        or "9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b" not in producer
    ):
        raise ValidationFailure("V166 MarkupSafe provenance producer drift")
    if (
        'DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V57"' not in renderer
        or 'PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V56"' not in renderer
        or "native-bootstrap-recipe.v43" not in renderer
        or "native-command-source-registry.v42" not in renderer
        or '"bytes": 16777216' not in renderer
        or "PEP_740_PROVENANCE_DYNAMIC_INCLUSION_PROOF" not in renderer
        or "9a5673890f36887ec0f26e7d3875fcdd7f53e96519ab1f0f9556cd7d3f8e911b" not in renderer
    ):
        raise ValidationFailure("V166 Native V57 renderer drift")
    if (
        '"TD-010F-A8-PRODUCT-CAPSULE-V57"' not in verifier
        or "normalizedDigestEvidence" not in verifier
        or "pep740StableCoreSHA256" not in verifier
        or "dynamic PEP 740 CAS object duplicate" not in verifier
    ):
        raise ValidationFailure("V166 Native V57 pair verifier drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V166 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V166 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V166 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v166"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V57",
        "integration_state": "ACTIVE_V57_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_AUTHORITY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v166",
        "task_io": "tetra.v1.roadmap.task-io.v166",
        "capabilities": "tetra.v1.external-capabilities.v162",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v162",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v166",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v166",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v162",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v166"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All forty-eight preserved HOST_I failures include the consumed V165 MarkupSafe provenance "
        "mismatch; every receipt is permanently consumed and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V165 Intel receipt is consumed. A future Product V166 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V57 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V165 failure preserves SOURCE_ARTIFACT_SIZE_MISMATCH, the exact MarkupSafe provenance "
        "source and object IDs, 9209 expected bytes and SHA-256 43f66187, and the 9210-byte "
        "limited prefix with SHA-256 0ab9c9e2, "
        "direct exit status and timestamps, the empty response set and CAS, network start, receipt "
        "consumption, no complete-response authority claim, and no retry or AMD capture."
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
        "Consume the exact Native V57 recipe V43, command registry V42, and destination set. Preserve "
        "all forty-eight consumed HOST_I attempts. Treat the V165 expected-plus-one digest only as a limited "
        "prefix. Capture the complete MarkupSafe provenance response under the exact 16 MiB maximum, record "
        "its actual CAS byte count and SHA-256, and require the exact stable-core SHA-256 after excluding only "
        "the dynamic Rekor inclusionProof. Keep that proof mandatory and cryptographically verify it with the "
        "full DSSE, Rekor, Fulcio, certificate-transparency, publisher, and source-subject checks. Keep the "
        "source ID, object ID, origin, path, signer identity, source archive, network policy, and redirects "
        "unchanged. Preserve Native V56 and "
        "all earlier historical replays. Build every successor kit with the repository-owned V57 launcher "
        "renderer and verify its exact bytes before receipt issuance. The current task permits no capture. "
        "A future task needs separate authority and one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. "
        "Do not change any object except AUTH-MARKUPSAFE-3_0_3-PROVENANCE. Do not bind the complete response "
        "to either expected-plus-one prefix digest. Do not exclude any field except inclusionProof from the "
        "stable core. Do not weaken or bypass PEP 740 DSSE, Rekor, Fulcio, certificate-transparency, publisher, "
        "or source-subject validation. Do not change Native V56 network, redirect, signer, source archive, or "
        "payload authority. "
        "Do not use a fixture, proxy, credential, repository mount, ambient trust root, or retry. Do not "
        "start AMD before Intel succeeds. Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V57 launcher, uses the V57 "
        "Intel root accepted by the active runner, and binds a fresh receipt. The complete MarkupSafe provenance "
        "object must fit the 16 MiB maximum, match the exact stable core, retain a valid dynamic inclusionProof, "
        "and pass the full PEP 740 cryptographic validation. "
        "Native V56 remains historical. The V165 "
        "failure remains sealed and every negative remains fail closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V165 "
        "MarkupSafe provenance expected-plus-one prefix mismatch consumed its receipt; the current task allowance is exhausted; "
        "any future Product V166 Intel capture requires separate authority and one fresh "
        "independently verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V57 renderer "
        "and select only the exact active V57 site output root; the receipt must bind recipe V43, "
        "registry V42, and the V57 destination set"
    )
    if "markupsafe-provenance-complete-response-authority-unknown" not in capability["invalidation"]:
        capability["invalidation"].append("markupsafe-provenance-complete-response-authority-unknown")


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
        "generation": "product-orchestration-v166",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_MARKUPSAFE_PROVENANCE_BOUNDED_CRYPTOGRAPHIC_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V165_MARKUPSAFE_PROVENANCE_EXPECTED_PLUS_ONE_PREFIX_NOT_COMPLETE_RESPONSE",
        "observed_failure_codes": ["SOURCE_ARTIFACT_SIZE_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": CAPTURE_ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "SOURCE_ARTIFACT_SIZE_MISMATCH",
        "latest_failed_attempt_analysis": "MARKUPSAFE_PROVENANCE_LIMITED_PREFIX_CANNOT_AUTHORIZE_COMPLETE_RESPONSE",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "RESPONSE_PREFIX_RECEIVED_SIZE_REJECTED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "MARKUPSAFE_PROVENANCE_SOURCE_OBJECT_EXPECTED_AND_LIMITED_PREFIX_BYTES_AND_DIGEST_BOUND",
        "latest_failed_attempt_source_archive_state": "UNCHANGED_MARKUPSAFE_SOURCE_ARCHIVE_AUTHORITY",
        "latest_failed_attempt_provenance_state": "COMPLETE_RESPONSE_BYTES_AND_SHA256_UNKNOWN_LIMITED_PREFIX_9210_SHA256_0AB9_ONLY",
        "failed_attempt_receipt_state": "ALL_FORTY_EIGHT_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:downloadExpected"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V165_SOURCE_COMMIT,
        "predecessor_authority_sha256": V165_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "CAPTURE_COMPLETE_MARKUPSAFE_PROVENANCE_UNDER_16_MIB_AND_RECORD_ACTUAL_CAS_IDENTITY",
        "producer_change": "ADVANCE_NATIVE_V56_TO_V57_BOUNDED_CRYPTOGRAPHIC_MARKUPSAFE_PROVENANCE_SUCCESSOR",
        "recipe_change": "MARKUPSAFE_PROVENANCE_EXACT_OBJECT_TO_BOUNDED_COMPLETE_STABLE_CORE_PROFILE_RECIPE_V42_TO_V43_REGISTRY_V41_TO_V42",
        "producer_acceptance_change": "EXACT_STABLE_CORE_PLUS_DYNAMIC_REKOR_INCLUSION_PROOF_AND_EXISTING_PEP740_CRYPTOGRAPHIC_VALIDATION",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V57_ACTIVE_WITH_V56_AND_EARLIER_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "exact_v165_markup_safe_provenance_limited_prefix_mismatch_preserved",
            "receipt_consumed_after_network_start",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "markup_safe_provenance_source_id_binding",
            "markup_safe_provenance_object_id_binding",
            "markup_safe_provenance_expected_bytes_binding",
            "markup_safe_provenance_received_bytes_binding",
            "expected_markup_safe_provenance_sha256_43f6_prefix_authority_binding",
            "limited_prefix_markup_safe_provenance_sha256_0ab9_binding",
            "complete_response_identity_explicitly_unknown",
            "bounded_complete_response_16_mib_maximum",
            "actual_complete_response_cas_identity_recording",
            "exact_markupsafe_provenance_stable_core_sha256_authority",
            "only_dynamic_inclusion_proof_excluded_from_stable_core",
            "dynamic_inclusion_proof_cryptographically_verified",
            "pep740_dsse_rekor_fulcio_ct_publisher_subject_validation_preserved",
            "no_source_url_recorded",
            "no_query_value_recorded",
            "no_payload_byte_recorded",
            "all_other_v56_acquisition_and_acceptance_unchanged",
            "historical_v56_and_earlier_replay",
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
    generation = _replace(copy.deepcopy(load_v165_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V166 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v167",
        "generation": "product-orchestration-v166",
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
        "predecessor_authority_sha256": V165_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V166_CACHE, _V166_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V166_CACHE is None or _V166_CACHE_ROOT != root:
        _V166_CACHE, _V166_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V166_CACHE)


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
        raise ValidationFailure("V166 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V166 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V166 {key} digest closure drift")
    predecessor = load_v165_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V166 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v165_snapshot(root)
    if generation.get("generation") != "product-orchestration-v166":
        raise ValidationFailure("V166 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V166 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V166 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v166"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V166 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V166 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V166 bounded cryptographic MarkupSafe provenance repair\n\n"
        "V166 preserves immutable V165 and all forty-eight consumed HOST_I attempts. The V165 capture "
        "failed closed on the MarkupSafe provenance object with SOURCE_ARTIFACT_SIZE_MISMATCH after "
        "network start. Its empty response set and CAS are sealed. The failure emitted the public source "
        "and object IDs, 9209 expected bytes and SHA-256 43f66187, and a 9210-byte limited prefix with "
        "SHA-256 0ab9c9e2. The complete response identity remains unknown. V166 advances Native V56 to "
        "V57, recipe V42 to V43, registry V41 to V42, and the output roots. It captures the complete "
        "provenance response under a 16 MiB maximum, records its actual CAS identity, and requires the exact "
        "stable core after excluding only inclusionProof. The dynamic proof and the full PEP 740 DSSE, Rekor, "
        "Fulcio, certificate-transparency, publisher, and source-subject checks remain mandatory. The source, "
        "PyPI endpoint, source archive, network, redirect, signer, and trust root stay unchanged. Native "
        "V56 stays historical. A future capture needs separate Product V166 authority and one fresh receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v166",
        "generation": "product-orchestration-v166",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v162",
        "generation": "product-orchestration-v166",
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
        "schema": "tetra.v1.roadmap.generation-closure.v161",
        "generation": "product-orchestration-v166",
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
        b"tetra-product-orchestration-v166\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v166",
        "manifest_version": 166,
        "generation": "product-orchestration-v166",
        "active": True,
        "predecessor": {"path": V165_POINTER, "sha256": V165_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V166 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V166 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V166 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V166 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V166 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v166-stage-", dir=root))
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
            raise ValidationFailure("published V166 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v166: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
