#!/usr/bin/env python3
"""Render Product V162 with the Native V53 protocols signature query acceptance."""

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
    """The V162 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V161_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v161.py"
V161_POINTER = "docs/contracts/release/v1-authority-manifest.v161.json"
V161_POINTER_SHA256 = "3273695afd66abbb36740454703b9a413df550aaead2495fc416f7d4095b8e19"
V161_SOURCE_COMMIT = "f9f8bb3c326a0f8158654418559dead93a3d5db6"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_wayland_protocols_signature_response_overrides_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v53.md"
NATIVE_AUTHORITY_SHA256 = "52424b97bd35e24c754d9f15421563608c1028c14cb4a2bed75a686f38749433"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v52/failed-attempts/"
    "HOST_I-V161-3addaced-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v52/diagnostics/"
    "wayland-protocols-signature-response-overrides-v162.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v53.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v53_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v53_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v53_wayland_protocols_signature_response_overrides_authority_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v53/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v53/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v39.json"
RECIPE_SHA256 = "699897d04d200f838e00b5244ec455c5c3e142dfdb23bdad560aed20977f5a82"
RECIPE_ID = "d97b80f4046955101cc466ea1f86b1a3f6b190a869c9fd5e5a9a64a1626113f2"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v38.json"
REGISTRY_SHA256 = "f87b32c39920a1494ba1ad10cfe16d4bedfe3f3c05612a3c24ebc7dcb88cd4cc"
REGISTRY_ID = "81a0b789eff0bfc520331dbd068cd10bcc6c42549d9748826a8b2b1248496724"
DESTINATION_SET_SHA256 = "707611930b833f2866dd2306043f2dc8550d755544944ea1b4ad47f95117ac74"
ATTEMPT_ID = "HOST_I-V161-ATTEMPT-2232032f-02d2-4b6f-a6f6-807b50de4195"
CAPTURE_ATTEMPT_ID = "3addaced542440d11340b4aeb2c9d39b9ac82468c2fdead0d9dc1e3ca261c29f"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v162"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v162"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V161 = _load_module(V161_MODULE_PATH, "tetra_product_orchestration_v161_for_v162")
_BASE = _V161._BASE
_PHASE_PROJECTION = _V161._PHASE_PROJECTION
_DESCENDANTS = _V161._DESCENDANTS
V161_OUTPUT_ORDER = _V161.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V161.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v162.json",
    "docs/contracts/release/v1-roadmap-task-io.v162.json",
    "docs/contracts/release/v1-external-capabilities.v158.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v158.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v162.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v162.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v163.json",
    "docs/contracts/release/v1-roadmap-coverage.v162.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v158.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v162.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v158.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v157.json",
    "docs/plans/2026-08-29-tetra-v1-product-orchestration-v162-"
    "native-source-capture-wayland-protocols-signature-response-overrides-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v162.json",
    "docs/contracts/release/v1-authority-manifest.v162.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V162_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v162_native_source_capture_wayland_protocols_signature_response_"
    "overrides_authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V161.SOURCE_PATHS,
    V161_POINTER,
    "scripts/release/v1_0/product_orchestration_v162.py",
    "scripts/release/v1_0/validate-v1-roadmap-v162.py",
    V162_TEST_PATH,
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
    "docs/contracts/release/native-bootstrap-recipe.v39.schema.json",
    "docs/contracts/release/native-command-source-registry.v38.schema.json",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
))))
_PATH_REPLACEMENTS = dict(zip(V161_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V161_RECEIPT_CONSUMED", "V162_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V52_FAILURE_RECEIPT_ONLY", "V53_NEW_WRITE_ONLY"),
    (TASK_ID, "latest_capture_failure_class", "WAYLAND_PROTOCOLS_SIGNATURE_COMPONENT_PROFILE_MATCH", "EXACT_RESPONSE_OVERRIDE_SUCCESSOR"),
    (TASK_ID, "network_state", "STARTED_LISTED_SIGNATURE_REDIRECT_QUERY_REJECTED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "producer_diagnostic", "EXACT_COMPONENT_PROFILES_SANITIZED", "PRESERVED_WITHOUT_RAW_VALUES"),
    (TASK_ID, "recipe_registry_destination", "V52_RECIPE_V38_REGISTRY_V37", "V53_RECIPE_V39_REGISTRY_V38"),
    (TASK_ID, "archive_redirect_and_query_acceptance", "V52_EXACT_PROTOCOLS_ARCHIVE_AUTHORITY", "PRESERVED_IN_V53"),
    (TASK_ID, "signature_redirect_acceptance", "V52_TWO_EXACT_PROTOCOLS_SIGNATURE_REDIRECTS", "PRESERVED_IN_V53"),
    (TASK_ID, "query_acceptance", "V52_FAIL_CLOSED_OTHER", "V53_EXACT_ACTIVE_ONLY_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES"),
)))
JOURNAL = ".product-orchestration-v162-transaction.json"
_V161_CACHE: dict[str, Any] | None = None
_V161_CACHE_ROOT: Path | None = None
_V162_CACHE: dict[str, Any] | None = None
_V162_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V161._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v162-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V162 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V162 source path is invalid: {path}")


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
        ("product-orchestration-v161", "product-orchestration-v162"),
        ("tetra.v1.roadmap.task-graph.v161", "tetra.v1.roadmap.task-graph.v162"),
        ("tetra.v1.roadmap.task-io.v161", "tetra.v1.roadmap.task-io.v162"),
        ("tetra.v1.external-capabilities.v157", "tetra.v1.external-capabilities.v158"),
        ("tetra.v1.roadmap.evidence-contracts.v157", "tetra.v1.roadmap.evidence-contracts.v158"),
        ("tetra.v1.roadmap.proof-registry.v161", "tetra.v1.roadmap.proof-registry.v162"),
        ("tetra.v1.roadmap.proof-case-manifest.v161", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v161", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v162", "tetra.v1.roadmap.invalidation-dag.v163"),
        ("tetra.v1.roadmap.coverage.v161", "tetra.v1.roadmap.coverage.v162"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v157", "tetra.v1.roadmap.local-output-contract-catalog.v158"),
        ("tetra.v1.roadmap-authority-registry.v161", "tetra.v1.roadmap-authority-registry.v162"),
        ("tetra.v1.roadmap.output-content-registry.v157", "tetra.v1.roadmap.output-content-registry.v158"),
        ("tetra.v1.roadmap.generation-closure.v156", "tetra.v1.roadmap.generation-closure.v157"),
        ("tetra.v1.authority-manifest.v161", "tetra.v1.authority-manifest.v162"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v161_snapshot(root: Path) -> None:
    global _V161_CACHE, _V161_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V161_POINTER) != V161_POINTER_SHA256:
        raise ValidationFailure("immutable Product V161 predecessor drift")
    if _V161_CACHE is None or _V161_CACHE_ROOT != root:
        manifest = json.loads((root / V161_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v161"
            or manifest.get("manifest_version") != 161
            or manifest.get("content_row_count") != len(V161_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V161 manifest shape drift")
        expected_paths = list(V161_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V161 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V161 content drift: {row['path']}")
        generation = _V161.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V161 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V161 proof closure drift")
        _V161_CACHE, _V161_CACHE_ROOT = generation, root


def load_v161_generation(root: Path) -> dict[str, Any]:
    validate_v161_snapshot(root)
    if _V161_CACHE is None:
        raise ValidationFailure("validated Product V161 predecessor is absent")
    return copy.deepcopy(_V161_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-wayland-protocols-signature-response-overrides-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-WAYLAND-PROTOCOLS-SIGNATURE-RESPONSE-OVERRIDES-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V161_POINTER}",
        f"predecessor_sha256={V161_POINTER_SHA256}",
        f"predecessor_source_commit={V161_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        "latest_failed_attempt_class=SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis=WAYLAND_PROTOCOLS_SIGNATURE_SECOND_REDIRECT_QUERY_COMPONENT_PROFILE_IS_UNLISTED",
        "latest_failed_attempt_network=STARTED_LISTED_SIGNATURE_REDIRECT_QUERY_REJECTED",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_output=FAILURE_RECEIPT_ONLY",
        f"latest_failed_attempt_evidence={FAILURE_PATH}",
        f"latest_failed_attempt_evidence_sha256={_digest(ROOT / FAILURE_PATH)}",
        f"repair_diagnostic={DIAGNOSTIC_PATH}",
        f"repair_diagnostic_sha256={_digest(ROOT / DIAGNOSTIC_PATH)}",
        f"native_authority={NATIVE_AUTHORITY_PATH}",
        f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        f"capture_producer={PRODUCER_PATH}",
        f"capture_producer_sha256={_digest(ROOT / PRODUCER_PATH)}",
        "capture_diagnostic_change=PRESERVE_SANITIZED_EXACT_KEY_SET_BASE_SIGV4_CONTENT_DISPOSITION_AND_CONTENT_TYPE_PROFILES",
        "capture_acceptance_change=ADD_EXACT_ACTIVE_ONLY_AWS_SIGV4_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_V1",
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
        "native_authority_change=V53_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_SUCCESSOR",
        "recipe_registry_destination_change=V52_V38_V37_TO_V53_V39_V38",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V162_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture Wayland protocols signature response-overrides authority successor\n\n"
        "Product V162 preserves immutable Product V161 and all forty-four consumed "
        "HOST_I attempts. The V161 attempt passed the exact Wayland protocols 1.49 archive "
        "authority and both exact protocols signature redirects. The exact second redirect "
        "contained the exact eight-pair, eight-key query, valid base AWS SigV4 fields, the exact "
        "protocols signature attachment filename, and application/pgp-signature content type. "
        "Native V52 classified the query as OTHER and rejected it fail closed. The failure receipt, "
        "empty response set, and empty CAS are sealed. The capability receipt remains permanently "
        "consumed. Query values were not recorded.\n\n"
        "The repair advances Native V52 to V53, recipe V38 to V39, and registry V37 to V38. "
        "Every source row, redirect tuple, payload identity, executable topology, and payload "
        "validation rule stays unchanged. V53 adds one active-only acceptance profile for the exact "
        "protocols signature second redirect. It requires the strict eight-key set, valid base SigV4 "
        "fields, the exact attachment filename, application/pgp-signature content type, and no extra "
        "or duplicate key. V52 stays immutable and historical. Every mutation remains fail closed. "
        "No raw query value is recorded. The signature must still contain exactly 566 bytes, match "
        "its frozen SHA-256, bind the frozen signer fingerprint, and verify the frozen 150612-byte "
        "archive under the unchanged OpenPGP profile. "
        "A future Intel attempt "
        "needs separate Product V162 authority and one fresh independently verified "
        "non-fixture receipt. AMD still waits for Intel success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V162 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V162 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or failure.get("source_commit") != V161_SOURCE_COMMIT
        or failure.get("authority_manifest_sha256") != V161_POINTER_SHA256
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("analyzed_failure_kind")
        != "WAYLAND_PROTOCOLS_SIGNATURE_SECOND_REDIRECT_QUERY_COMPONENT_PROFILE_IS_UNLISTED"
        or not failure.get("failure_message", "").startswith(
            "SOURCE_SIGNATURE_INVALID: HTTP listed redirect identity mismatch: "
        )
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("network_capture_started") is not True
        or failure.get("capture_output_created") is not True
        or failure.get("amd_capture_started") is not False
        or failure.get("cas_regular_file_count") != 0
        or failure.get("response_set_bytes") != 0
        or failure.get("source_id_observed") is not True
        or failure.get("source_id") != "SL-WAYLAND-PROTOCOLS-1_49"
        or failure.get("object_id_observed") is not True
        or failure.get("object_id") != "SIG-WAYLAND-PROTOCOLS-1_49"
        or failure.get("redirect_ordinal_observed") is not True
        or failure.get("redirect_ordinal") != 1
        or failure.get("expected_redirect_count") != 2
        or failure.get("redirect_status_observed") != 302
        or failure.get("redirect_source_identity_observed") is not True
        or failure.get("redirect_source_identity")
        != "https://gitlab.freedesktop.org/-/project/2891/uploads/2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig"
        or failure.get("redirect_destination_identity")
        != "https://fsn1.your-objectstorage.com/fdo-gitlab-uploads/%40hashed/09/c2/09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig"
        or failure.get("redirect_destination_identity_observed") is not True
        or failure.get("destination_query_present") is not True
        or failure.get("destination_query_profile") != "OTHER"
        or failure.get("destination_query_pair_count") != 8
        or failure.get("destination_query_key_count") != 8
        or failure.get("destination_query_key_set_sha256")
        != "b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9"
        or failure.get("destination_query_exact_key_set") is not True
        or failure.get("destination_query_base_sigv4_profile") != "VALID"
        or failure.get("destination_query_content_disposition_profile")
        != "ATTACHMENT_PROTOCOLS_SIGNATURE_FILENAME"
        or failure.get("destination_query_content_type_profile")
        != "APPLICATION_PGP_SIGNATURE"
        or failure.get("destination_userinfo_present") is not False
        or failure.get("destination_fragment_present") is not False
        or failure.get("source_archive_identity_observed") is not False
        or failure.get("transport_connection_established") is not True
    ):
        raise ValidationFailure("V161 Wayland protocols failed-attempt evidence drift")
    if (
        diagnostic.get("observed_failure", {}).get("capture_attempt_id") != failure.get("capture_attempt_id")
        or diagnostic.get("observed_failure", {}).get("destination_query_exact_key_set") is not True
        or diagnostic.get("observed_failure", {}).get("destination_query_base_sigv4_profile") != "VALID"
        or diagnostic.get("observed_failure", {}).get("destination_query_content_disposition_profile")
        != "ATTACHMENT_PROTOCOLS_SIGNATURE_FILENAME"
        or diagnostic.get("observed_failure", {}).get("destination_query_content_type_profile")
        != "APPLICATION_PGP_SIGNATURE"
        or diagnostic.get("observed_failure", {}).get("destination_query_values_recorded") is not False
        or diagnostic.get("schema")
        != "tetra.v1.native-source-capture-wayland-protocols-signature-response-overrides-diagnosis.v1"
        or diagnostic.get("root_cause", {}).get("confirmed")
        != "NATIVE_V52_HAS_NO_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDE_PROFILE_WHILE_ALL_SANITIZED_COMPONENTS_MATCH_THE_EXISTING_STRICT_SIGV4_RESPONSE_OVERRIDE_BOUNDARY"
        or diagnostic.get("root_cause", {}).get("safety_boundary")
        != "ACCEPT_ONLY_THE_EXACT_PROTOCOLS_SIGNATURE_SECOND_REDIRECT_TUPLE_AND_STRICT_COMPONENT_PROFILE_WITHOUT_RECORDING_QUERY_VALUES"
        or diagnostic.get("selected_successor", {}).get("decision_id")
        != "TD-010F-A8-PRODUCT-CAPSULE-V53"
        or diagnostic.get("selected_successor", {}).get("acceptance_scope")
        != "ONLY_SL_WAYLAND_PROTOCOLS_1_49_EXACT_PROJECT_2891_SIGNATURE_UPLOAD_TO_EXACT_SIGNATURE_OBJECT_STORAGE_PATH_WITH_STRICT_SIGV4_ATTACHMENT_FILENAME_AND_PGP_CONTENT_TYPE"
        or diagnostic.get("selected_successor", {}).get("implementation")
        != "ADD_ONE_EXACT_ACTIVE_ONLY_AWS_SIGV4_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_V1_PROFILE"
        or diagnostic.get("selected_successor", {}).get("historical_v52_acceptance_changed") is not False
        or diagnostic.get("selected_successor", {}).get("payload_validation")
        != "UNCHANGED_FROZEN_566_BYTES_SHA256_SIGNER_FINGERPRINT_AND_OPENPGP_VERIFICATION"
        or diagnostic.get("selected_successor", {}).get("query_values_recorded") is not False
        or diagnostic.get("selected_successor", {}).get("source_archive_or_redirect_authority_changed") is not False
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V162 Wayland protocols query diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v53_for_v162")
    rendered = launcher.render_run_site().decode()
    rendered_package = launcher.render_package_evidence().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or INTEL_OUTPUT not in rendered_package or AMD_OUTPUT not in rendered_package
        or "tetra-v162-$site-evidence.tar.gz" not in rendered_package
        or "native-toolchain-v52/source-intel" in rendered
        or "native-toolchain-v52/source-amd" in rendered
        or "native-toolchain-v52/" in rendered_package
    ):
        raise ValidationFailure("V162 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    renderer = (root / NATIVE_RENDERER_PATH).read_text()
    if (
        'decisionID             = "TD-010F-A8-PRODUCT-CAPSULE-V53"' not in producer
        or "contract.ValidateExecutableRecipeV39" not in producer
        or "contract.ValidateExecutableRecipeV38" not in producer
        or "contract.ValidateExecutableRecipeV36" not in producer
        or "contract.ValidateExecutableRecipeV35" not in producer
        or "contract.ValidateExecutableRecipeV34" not in producer
        or "contract.ValidateExecutableRecipeV33" not in producer
        or "contract.ValidateExecutableRecipeV32" not in producer
        or "waylandSignatureRedirect" not in producer
        or "SIG-WAYLAND-PROTOCOLS-1_49" not in producer
        or "wayland-protocols-1.49.tar.xz.sig" not in producer
        or "2eef3050ed35526c58d0d361f7b822b2" not in producer
        or "SIG-WAYLAND-1_25" not in producer
        or "wayland-1.25.0.tar.xz.sig" not in producer
        or "destination_query_exact_key_set" not in producer
        or "destination_query_base_sigv4_profile" not in producer
        or "destination_query_content_disposition_profile" not in producer
        or "destination_query_content_type_profile" not in producer
        or "ATTACHMENT_PROTOCOLS_SIGNATURE_FILENAME" not in producer
        or "waylandProtocolsSignatureUploadPath" not in producer
        or "waylandProtocolsSignatureObjectStoragePath" not in producer
        or '"application/pgp-signature"' not in producer
        or "waylandProtocolsUploadPath" not in producer
        or "waylandProtocolsObjectStoragePath" not in producer
        or "protocolsTerminalPath" not in producer
        or "2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig" not in producer
        or "AWS_SIGV4_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_V1" not in producer
        or '"wayland-protocols-1.49.tar.xz.sig"' not in producer
        or "authorityDecisionID == decisionID" not in producer
    ):
        raise ValidationFailure("V162 exact response-override producer drift")
    if (
        '"SL-WAYLAND-PROTOCOLS-1_49"' not in renderer
        or '"gitlab.freedesktop.org"' not in renderer
        or '"fsn1.your-objectstorage.com"' not in renderer
        or "/-/project/2891/uploads/" not in renderer
        or "/fdo-gitlab-uploads/%40hashed/09/c2/" not in renderer
        or "09c2a7bba8d858ad8cdcef6f5376da964432a866098797690c22fd25468a560f/" not in renderer
        or "7ed597f0cad076a17fe36f8860596f8c/wayland-protocols-1.49.tar.xz" not in renderer
        or "2eef3050ed35526c58d0d361f7b822b2/wayland-protocols-1.49.tar.xz.sig" not in producer
    ):
        raise ValidationFailure("V162 exact Wayland protocols renderer drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V162 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V162 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V162 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v162"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V53",
        "integration_state": "ACTIVE_V53_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v162",
        "task_io": "tetra.v1.roadmap.task-io.v162",
        "capabilities": "tetra.v1.external-capabilities.v158",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v158",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v162",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v162",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v158",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v162"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All forty-four preserved HOST_I failures include the consumed V161 Wayland "
        "protocols signature second-redirect component-profile rejection; every receipt is permanently consumed "
        "and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V161 Intel receipt is consumed. A future Product V162 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V53 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V161 failure preserves SOURCE_SIGNATURE_INVALID, the exact Wayland protocols "
        "source and signature object IDs, redirect ordinal 1, expected redirect count 2, status "
        "302, the exact project 2891 signature upload source and object-storage destination, presence "
        "of an eight-pair, eight-key OTHER query, its strict key-set SHA-256, exact-key-set match, "
        "valid base SigV4 profile, exact protocols signature attachment filename, PGP signature "
        "content type, absence of destination user information and fragment, direct exit status and "
        "timestamps, the empty response set and CAS, and no retry or AMD capture. No raw query value "
        "is recorded."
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
        "Consume the exact Native V53 recipe V39, command registry V38 and destination "
        "set without changing any acquisition row or authentication object. Preserve all "
        "forty-four consumed HOST_I attempts. The V161 attempt passed the exact protocols archive "
        "redirect, signed-query authority, and both exact signature redirects, then rejected the second "
        "redirect because its exact eight-pair, eight-key query component profile had no accepted "
        "protocols signature response override. Keep every source row, redirect tuple, payload identity, "
        "and payload validation rule unchanged. Accept only the exact active V53 protocols signature "
        "response-override profile with the strict key set, valid base SigV4 fields, exact attachment "
        "filename, and PGP signature content type. Do not record raw query values. Preserve Native V52 "
        "and all earlier historical replays. Build every successor kit with the repository-owned V53 "
        "launcher renderer and verify its exact bytes before receipt issuance. The current task permits "
        "no capture. A future task needs separate authority and one fresh receipt. Do not start AMD "
        "before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. "
        "Do not accept any mutation of the observed query, a third protocols signature redirect, changed "
        "status, host, path, object identity, fragment, user information, extra key, duplicate key, "
        "algorithm, attachment filename, or content type. Do not record raw query values. Do not change "
        "Native V53 acquisition or payload validation, "
        "network, source, hash, or authentication authority, use a fixture, proxy, credential, "
        "repository mount, ambient trust root, retry, or start AMD before Intel succeeds. "
        "Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V53 launcher, "
        "uses the V53 Intel root accepted by the active runner, and binds a fresh receipt. "
        "The exact protocols signature response-override profile is accepted only for the active V53 "
        "decision. Native V52 rejects it during historical replay. Any failure binds the sanitized source, "
        "destination, status, ordinal, expected redirect count, exact key set, base SigV4 profile, response "
        "content-disposition profile, and response content-type profile without raw values or credentials. "
        "The V161 "
        "failure remains sealed and every negative remains fail-closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V161 "
        "Wayland protocols signature component-profile rejection consumed its receipt; the current task allowance is exhausted; "
        "any future Product V162 Intel capture requires separate authority and one fresh "
        "independently verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V53 renderer "
        "and select only the exact active V53 site output root; the receipt must bind recipe V39, "
        "registry V38, and the V53 destination set"
    )
    if "wayland-protocols-signature-response-overrides-unlisted" not in capability["invalidation"]:
        capability["invalidation"].append("wayland-protocols-signature-response-overrides-unlisted")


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
        "generation": "product-orchestration-v162",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V161_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_UNLISTED",
        "observed_failure_codes": ["SOURCE_SIGNATURE_INVALID"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": CAPTURE_ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis": "WAYLAND_PROTOCOLS_SIGNATURE_SECOND_REDIRECT_QUERY_COMPONENT_PROFILE_IS_UNLISTED",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "CONNECTION_ESTABLISHED_LISTED_SIGNATURE_REDIRECT_QUERY_REJECTED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "OBSERVED_EXACT_PROTOCOLS_PROJECT_2891_SIGNATURE_UPLOAD_SOURCE_AND_OBJECT_STORAGE_DESTINATION_WITH_EXACT_EIGHT_KEY_SET_VALID_BASE_SIGV4_ATTACHMENT_PROTOCOLS_SIGNATURE_FILENAME_APPLICATION_PGP_SIGNATURE_NO_USERINFO_OR_FRAGMENT",
        "latest_failed_attempt_source_archive_state": "NOT_DOWNLOADED",
        "failed_attempt_receipt_state": "ALL_FORTY_FOUR_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:downloadExpected"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V161_SOURCE_COMMIT,
        "predecessor_authority_sha256": V161_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "ACCEPT_EXACT_ACTIVE_ONLY_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_WITHOUT_RAW_VALUES",
        "producer_change": "ADVANCE_NATIVE_V52_TO_V53_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_SUCCESSOR",
        "recipe_change": "UNCHANGED_SOURCE_ROWS_RECIPE_V38_TO_V39_REGISTRY_V37_TO_V38",
        "producer_acceptance_change": "ADD_EXACT_ACTIVE_ONLY_AWS_SIGV4_WAYLAND_PROTOCOLS_SIGNATURE_RESPONSE_OVERRIDES_V1",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V53_ACTIVE_WITH_V52_AND_EARLIER_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "wayland_protocols_signature_response_overrides_unlisted",
            "observed_exact_second_signature_redirect_query_shape",
            "exact_project_2891_upload_source",
            "exact_object_storage_destination",
            "destination_query_present_other_eight_pairs_eight_keys",
            "destination_query_key_set_sha256_binding",
            "destination_userinfo_and_fragment_absent",
            "frozen_protocols_signature_identity",
            "receipt_consumed_after_network_start",
            "raw_log_sha256_binding",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "sanitized_signature_redirect_query_shape",
            "sanitized_exact_query_key_set_profile",
            "sanitized_base_sigv4_profile",
            "sanitized_response_content_disposition_profile",
            "sanitized_response_content_type_profile",
            "no_raw_query_values_recorded",
            "exact_active_v53_protocols_signature_response_overrides_acceptance",
            "active_only_v53_acceptance_guard",
            "historical_v52_protocols_signature_query_rejection",
            "mutation_profiles_fail_closed",
            "unchanged_v52_and_earlier_historical_and_archive_acceptance",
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
    generation = _replace(copy.deepcopy(load_v161_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V162 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v163",
        "generation": "product-orchestration-v162",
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
        "predecessor_authority_sha256": V161_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V162_CACHE, _V162_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V162_CACHE is None or _V162_CACHE_ROOT != root:
        _V162_CACHE, _V162_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V162_CACHE)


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
        raise ValidationFailure("V162 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V162 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V162 {key} digest closure drift")
    predecessor = load_v161_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V162 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v161_snapshot(root)
    if generation.get("generation") != "product-orchestration-v162":
        raise ValidationFailure("V162 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V162 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V162 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v162"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V162 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V162 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V162 Wayland protocols signature response-overrides\n\n"
        "V162 preserves immutable V161 and all forty-four consumed HOST_I attempts. "
        "The V161 attempt passed the exact protocols archive authority and both exact protocols "
        "signature redirects. It then rejected the listed second redirect because the destination "
        "contained the exact eight-key set, valid base SigV4 fields, the exact protocols signature "
        "attachment filename, and PGP signature content type. V162 advances Native V52 to V53, recipe "
        "V38 to V39, registry V37 to V38, and the output roots. It does not change any source row, "
        "redirect tuple, payload identity, or payload validation rule. V53 accepts only the exact active "
        "protocols signature response-override profile. Native V52 stays historical and rejects it. It "
        "records no raw query value. Every mutated or unlisted redirect remains fail closed. A future "
        "capture needs separate Product V162 authority and one fresh receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v162",
        "generation": "product-orchestration-v162",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v158",
        "generation": "product-orchestration-v162",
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
        "schema": "tetra.v1.roadmap.generation-closure.v157",
        "generation": "product-orchestration-v162",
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
        b"tetra-product-orchestration-v162\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v162",
        "manifest_version": 162,
        "generation": "product-orchestration-v162",
        "active": True,
        "predecessor": {"path": V161_POINTER, "sha256": V161_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V162 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V162 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V162 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V162 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V162 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v162-stage-", dir=root))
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
            raise ValidationFailure("published V162 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v162: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
