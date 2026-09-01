#!/usr/bin/env python3
"""Render Product V153 with the Native V44 signature response-override repair."""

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
    """The V153 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V152_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v152.py"
V152_POINTER = "docs/contracts/release/v1-authority-manifest.v152.json"
V152_POINTER_SHA256 = "bd731c65f09754962f31538e2e4841622fc47f0fe7fef7f7cbbe80afc293423e"
V152_SOURCE_COMMIT = "ad67c23cfd8ca99c3154f1cb963b8b1eb78fe095"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_wayland_signature_response_overrides_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v44.md"
NATIVE_AUTHORITY_SHA256 = "a3aaac7fc88196dfa80296cc615465c1cf35a02d4d5c118f368ea018bc84d91d"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v43/failed-attempts/"
    "HOST_I-V152-c1ef04b7-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v43/diagnostics/"
    "wayland-signature-response-overrides-v153.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v44.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v44_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v44_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v44_wayland_signature_response_overrides_authority_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v44/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v44/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v30.json"
RECIPE_SHA256 = "e7387afe909bc7672ad4f4c25554d03100e9608f7c343518eda2957caaa56e55"
RECIPE_ID = "03f258b3c211ea60e421f79cb63ec02415425df097c137189d7f6b5e72e6fe6b"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v29.json"
REGISTRY_SHA256 = "c7f29cf77e463fc747cd86f131c24591630be406bafc3caa6426ce033355871c"
REGISTRY_ID = "0849067bc9b6b9dfabe0e8befe4eea3a88b48bda3e01247dc9a5cc50154710b8"
DESTINATION_SET_SHA256 = "0527d555cb3323f979218229985f9e9dd19f00fa88921bcdd71c1e60f1877bfb"
ATTEMPT_ID = "HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66"
CAPTURE_ATTEMPT_ID = "c1ef04b75c14106114f4a810df822d27f2e779ae6ca868953a4a39dae7328b3e"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v153"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v153"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V152 = _load_module(V152_MODULE_PATH, "tetra_product_orchestration_v152_for_v153")
_BASE = _V152._BASE
_PHASE_PROJECTION = _V152._PHASE_PROJECTION
_DESCENDANTS = _V152._DESCENDANTS
V152_OUTPUT_ORDER = _V152.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V152.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v153.json",
    "docs/contracts/release/v1-roadmap-task-io.v153.json",
    "docs/contracts/release/v1-external-capabilities.v149.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v149.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v153.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v153.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v154.json",
    "docs/contracts/release/v1-roadmap-coverage.v153.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v149.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v153.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v149.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v148.json",
    "docs/plans/2026-08-28-tetra-v1-product-orchestration-v153-"
    "native-source-capture-wayland-signature-response-overrides-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v153.json",
    "docs/contracts/release/v1-authority-manifest.v153.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V153_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v153_native_source_capture_wayland_signature_response_overrides_"
    "authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V152.SOURCE_PATHS,
    V152_POINTER,
    "scripts/release/v1_0/product_orchestration_v153.py",
    "scripts/release/v1_0/validate-v1-roadmap-v153.py",
    V153_TEST_PATH,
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
    "docs/contracts/release/native-bootstrap-recipe.v30.schema.json",
    "docs/contracts/release/native-command-source-registry.v29.schema.json",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
))))
_PATH_REPLACEMENTS = dict(zip(V152_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V152_RECEIPT_CONSUMED", "V153_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V43_FAILURE_RECEIPT_ONLY", "V44_NEW_WRITE_ONLY"),
    (TASK_ID, "latest_capture_failure_class", "WAYLAND_SIGNATURE_RESPONSE_OVERRIDE_PROFILE_MISMATCH", "STRICT_WAYLAND_SIGNATURE_RESPONSE_OVERRIDE_SUCCESSOR"),
    (TASK_ID, "network_state", "STARTED_REDIRECT_REJECTED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "producer_diagnostic", "SIGNATURE_RESPONSE_OVERRIDE_PROFILE_OTHER", "EXACT_SIGNATURE_AWS_SIGV4_RESPONSE_OVERRIDE_PROFILE"),
    (TASK_ID, "recipe_registry_destination", "V43_RECIPE_V29_REGISTRY_V28", "V44_RECIPE_V30_REGISTRY_V29"),
    (TASK_ID, "redirect_acceptance", "SIGNATURE_QUERY_PROFILE_OTHER", "EXACT_SIGNATURE_RESPONSE_OVERRIDE_PROFILE_ONLY"),
)))
JOURNAL = ".product-orchestration-v153-transaction.json"
_V152_CACHE: dict[str, Any] | None = None
_V152_CACHE_ROOT: Path | None = None
_V153_CACHE: dict[str, Any] | None = None
_V153_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V152._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v153-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V153 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V153 source path is invalid: {path}")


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
        ("product-orchestration-v152", "product-orchestration-v153"),
        ("tetra.v1.roadmap.task-graph.v152", "tetra.v1.roadmap.task-graph.v153"),
        ("tetra.v1.roadmap.task-io.v152", "tetra.v1.roadmap.task-io.v153"),
        ("tetra.v1.external-capabilities.v148", "tetra.v1.external-capabilities.v149"),
        ("tetra.v1.roadmap.evidence-contracts.v148", "tetra.v1.roadmap.evidence-contracts.v149"),
        ("tetra.v1.roadmap.proof-registry.v152", "tetra.v1.roadmap.proof-registry.v153"),
        ("tetra.v1.roadmap.proof-case-manifest.v152", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v152", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v153", "tetra.v1.roadmap.invalidation-dag.v154"),
        ("tetra.v1.roadmap.coverage.v152", "tetra.v1.roadmap.coverage.v153"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v148", "tetra.v1.roadmap.local-output-contract-catalog.v149"),
        ("tetra.v1.roadmap-authority-registry.v152", "tetra.v1.roadmap-authority-registry.v153"),
        ("tetra.v1.roadmap.output-content-registry.v148", "tetra.v1.roadmap.output-content-registry.v149"),
        ("tetra.v1.roadmap.generation-closure.v147", "tetra.v1.roadmap.generation-closure.v148"),
        ("tetra.v1.authority-manifest.v152", "tetra.v1.authority-manifest.v153"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v152_snapshot(root: Path) -> None:
    global _V152_CACHE, _V152_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V152_POINTER) != V152_POINTER_SHA256:
        raise ValidationFailure("immutable Product V152 predecessor drift")
    if _V152_CACHE is None or _V152_CACHE_ROOT != root:
        manifest = json.loads((root / V152_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v152"
            or manifest.get("manifest_version") != 152
            or manifest.get("content_row_count") != len(V152_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V152 manifest shape drift")
        expected_paths = list(V152_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V152 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V152 content drift: {row['path']}")
        generation = _V152.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V152 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V152 proof closure drift")
        _V152_CACHE, _V152_CACHE_ROOT = generation, root


def load_v152_generation(root: Path) -> dict[str, Any]:
    validate_v152_snapshot(root)
    if _V152_CACHE is None:
        raise ValidationFailure("validated Product V152 predecessor is absent")
    return copy.deepcopy(_V152_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-wayland-signature-response-overrides-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-WAYLAND-SIGNATURE-RESPONSE-OVERRIDES-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V152_POINTER}",
        f"predecessor_sha256={V152_POINTER_SHA256}",
        f"predecessor_source_commit={V152_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        "latest_failed_attempt_class=SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis=WAYLAND_SIGNATURE_SECOND_REDIRECT_RESPONSE_OVERRIDE_PROFILE_MISMATCH",
        "latest_failed_attempt_network=STARTED_REDIRECT_REJECTED",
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
        "capture_diagnostic_change=CLASSIFY_EXACT_SIGNATURE_AWS_SIGV4_RESPONSE_OVERRIDE_PROFILE_WITHOUT_VALUES",
        "capture_acceptance_change=EXACT_SIGNATURE_RESPONSE_OVERRIDE_PROFILE_ONLY",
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
        "native_authority_change=V44_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_SUCCESSOR",
        "recipe_registry_destination_change=V43_V29_V28_TO_V44_V30_V29",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V153_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture Wayland signature response-override authority successor\n\n"
        "Product V153 preserves immutable Product V152 and all thirty-five consumed "
        "HOST_I attempts. The V152 attempt reached the exact second redirect for "
        "SIG-WAYLAND-1_25 and rejected its eight-key response-override query because "
        "Native V43 classified the signature query as OTHER. The failure receipt, empty response "
        "set, and empty CAS are sealed. The capability receipt remains permanently "
        "consumed. Its attempt authority was "
        "HOST_I-V152-ATTEMPT-eba0f7ce-2064-4070-92f5-86aaae604d66.\n\n"
        "The repair advances Native V43 to V44, recipe V29 to V30, and registry V28 to "
        "V29. It preserves every acquisition row and authentication object. It accepts "
        "only the exact second signature redirect tuple with the strict eight-key AWS "
        "SigV4 fields, exact optional signature filename, and exact application/octet-stream "
        "set. Duplicate, missing, extra, malformed, archive-filename, other-filename, "
        "source, path, host, status, user-information, and fragment mutations stay fail "
        "closed. The archive response-override profile is unchanged. The signature "
        "payload must still match its frozen size and SHA-256 and pass OpenPGP "
        "verification. A future Intel attempt needs separate Product V153 authority "
        "and one fresh independently verified non-fixture receipt. AMD still waits for "
        "Intel success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V153 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V153 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or failure.get("source_commit") != V152_SOURCE_COMMIT
        or failure.get("authority_manifest_sha256") != V152_POINTER_SHA256
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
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
        or failure.get("source_id") != "SL-WAYLAND-1_25"
        or failure.get("object_id_observed") is not True
        or failure.get("object_id") != "SIG-WAYLAND-1_25"
        or failure.get("redirect_ordinal") != 1
        or failure.get("expected_redirect_count") != 2
        or failure.get("redirect_status_observed") != 302
        or failure.get("redirect_source_identity")
        != "https://gitlab.freedesktop.org/-/project/121/uploads/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig"
        or failure.get("redirect_destination_identity")
        != "https://fsn1.your-objectstorage.com/fdo-gitlab-uploads/%40hashed/89/aa/89aa1e580023722db67646e8149eb246c748e180e34a1cf679ab0b41a416d904/3adc293987ec20e30e523a705a8ddeed/wayland-1.25.0.tar.xz.sig"
        or failure.get("redirect_destination_identity_observed") is not True
        or failure.get("destination_query_present") is not True
        or failure.get("destination_query_profile") != "OTHER"
        or failure.get("destination_query_pair_count") != 8
        or failure.get("destination_query_key_count") != 8
        or failure.get("destination_query_key_set_sha256")
        != "b2719c5e7363895b48a1905348bb64ce60e93e87fc3eb4ec01299cacabd6fcf9"
        or failure.get("destination_query_values_recorded") is not False
    ):
        raise ValidationFailure("V152 response-override failed-attempt evidence drift")
    if (
        diagnostic.get("observed_failure", {}).get("capture_attempt_id") != failure.get("capture_attempt_id")
        or diagnostic.get("root_cause", {}).get("failure_mechanism")
        != "THE_SIGNATURE_SECOND_REDIRECT_HAS_THE_EXACT_ACCEPTED_EIGHT_KEY_SET_BUT_IS_CLASSIFIED_OTHER_BECAUSE_ITS_RESPONSE_CONTENT_DISPOSITION_NAMES_THE_DETACHED_SIGNATURE"
        or diagnostic.get("selected_successor", {}).get("decision_id")
        != "TD-010F-A8-PRODUCT-CAPSULE-V44"
        or diagnostic.get("selected_successor", {}).get("acceptance_scope")
        != "ONLY_SL_WAYLAND_1_25_EXACT_SIGNATURE_UPLOAD_TO_EXACT_SIGNATURE_OBJECT_STORAGE_PATH_WITH_THE_STRICT_EIGHT_KEY_AWS_SIGV4_RESPONSE_OVERRIDE_PROFILE_AND_EXACT_SIGNATURE_FILENAME"
        or diagnostic.get("selected_successor", {}).get("implementation")
        != "ADD_A_SIGNATURE_SPECIFIC_RESPONSE_OVERRIDE_PROFILE_WITHOUT_RELAXING_THE_ARCHIVE_PROFILE"
        or diagnostic.get("selected_successor", {}).get("payload_validation")
        != "UNCHANGED_FROZEN_566_BYTES_SHA256_AND_OPENPGP_VERIFICATION"
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V153 signature response-override diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v44_for_v153")
    rendered = launcher.render_run_site().decode()
    rendered_package = launcher.render_package_evidence().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or INTEL_OUTPUT not in rendered_package or AMD_OUTPUT not in rendered_package
        or "tetra-v153-$site-evidence.tar.gz" not in rendered_package
        or "native-toolchain-v43/source-intel" in rendered
        or "native-toolchain-v43/source-amd" in rendered
        or "native-toolchain-v43/" in rendered_package
    ):
        raise ValidationFailure("V153 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    if (
        'decisionID             = "TD-010F-A8-PRODUCT-CAPSULE-V44"' not in producer
        or "contract.ValidateExecutableRecipeV30" not in producer
        or "contract.ValidateExecutableRecipeV29" not in producer
        or "waylandSignatureRedirect" not in producer
        or "SIG-WAYLAND-1_25" not in producer
        or "wayland-1.25.0.tar.xz.sig" not in producer
        or "AWS_SIGV4_SIGNATURE_RESPONSE_OVERRIDES_V1" not in producer
    ):
        raise ValidationFailure("V153 diagnostic-capable producer drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V153 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V153 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V153 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v153"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V44",
        "integration_state": "ACTIVE_V44_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_RECOVERY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v153",
        "task_io": "tetra.v1.roadmap.task-io.v153",
        "capabilities": "tetra.v1.external-capabilities.v149",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v149",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v153",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v153",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v149",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v153"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All thirty-five preserved HOST_I failures include the consumed V152 Wayland "
        "detached-signature response-override rejection; every receipt is permanently consumed and no "
        "same-generation retry occurred."
    )
    requirements[-1] = (
        "The V152 Intel receipt is consumed. A future Product V153 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V44 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V152 failure preserves SOURCE_SIGNATURE_INVALID, source and object IDs, "
        "redirect ordinal 1, expected redirect count 2, the exact observed source, status, "
        "and destination identities, the eight-key query shape without values, direct exit "
        "status and timestamps, the empty response set and CAS, and no retry or AMD capture."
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
        "Consume the exact Native V44 recipe V30, command registry V29 and destination "
        "set without changing any acquisition row or authentication object. Preserve all "
        "thirty-five consumed HOST_I attempts. The V152 attempt proved that the exact GitLab "
        "project upload path returns the frozen object-storage redirect with the known eight-key "
        "response-override shape. Accept only that exact signature tuple and strict AWS SigV4 "
        "profile. Keep the archive profile unchanged. Build every "
        "successor kit with the repository-owned V44 "
        "launcher renderer and verify its exact bytes before receipt issuance. The current "
        "task permits no capture. A future task "
        "needs separate authority and one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. "
        "Do not relax either exact signature redirect, the archive query profile, or accept an alternate tuple. Do not change Native V44 acquisition, "
        "network, source, hash, or authentication authority, use a fixture, proxy, credential, "
        "repository mount, ambient trust root, retry, or start AMD before Intel succeeds. "
        "Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V44 launcher, "
        "uses the V44 Intel root accepted by the active runner, and binds a fresh receipt. "
        "If the query still differs, the failure binds the expected and observed safe "
        "identity context without credentials or query values. The V152 "
        "failure remains sealed and every negative remains fail-closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V152 "
        "Wayland detached-signature response-override rejection consumed its receipt; the current task allowance is exhausted; "
        "any future Product V153 Intel capture requires separate authority and one fresh "
        "independently verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V44 renderer "
        "and select only the exact active V44 site output root; the receipt must bind recipe V30, "
        "registry V29, and the V44 destination set"
    )
    if "wayland-signature-response-overrides-not-accepted" not in capability["invalidation"]:
        capability["invalidation"].append("wayland-signature-response-overrides-not-accepted")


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
        "generation": "product-orchestration-v153",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_WAYLAND_SIGNATURE_RESPONSE_OVERRIDES_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V152_WAYLAND_SIGNATURE_RESPONSE_OVERRIDE_PROFILE_MISMATCH",
        "observed_failure_codes": ["SOURCE_SIGNATURE_INVALID"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": CAPTURE_ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis": "WAYLAND_SIGNATURE_SECOND_REDIRECT_RESPONSE_OVERRIDE_PROFILE_MISMATCH",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "CONNECTION_ESTABLISHED_REDIRECT_REJECTED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "OBSERVED_EXACT_SIGNATURE_SOURCE_STATUS_DESTINATION_AND_EIGHT_KEY_QUERY_SHAPE",
        "latest_failed_attempt_source_archive_state": "NOT_DOWNLOADED",
        "failed_attempt_receipt_state": "ALL_THIRTY_FIVE_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:downloadExpected"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V152_SOURCE_COMMIT,
        "predecessor_authority_sha256": V152_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "BIND_EXACT_WAYLAND_SIGNATURE_AWS_SIGV4_RESPONSE_OVERRIDE_PROFILE",
        "producer_change": "ADVANCE_NATIVE_V43_TO_V44_EXACT_WAYLAND_SIGNATURE_RESPONSE_OVERRIDE_SUCCESSOR",
        "recipe_change": "IDENTITY_ONLY_V29_TO_V30",
        "producer_acceptance_change": "EXACT_SIGNATURE_TUPLE_EIGHT_KEY_SIGV4_FIELDS_FILENAME_AND_CONTENT_TYPE_ONLY",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V44_ACTIVE_WITH_V43_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "wayland_signature_response_override_profile_mismatch",
            "observed_signature_second_source_status_destination_query_shape",
            "frozen_signature_object_identity",
            "receipt_consumed_after_network_start",
            "raw_log_sha256_binding",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "strict_wayland_signature_response_override_profile",
            "unchanged_archive_response_override_profile",
            "identity_only_recipe_and_registry_successor",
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
    generation = _replace(copy.deepcopy(load_v152_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V153 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v154",
        "generation": "product-orchestration-v153",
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
        "predecessor_authority_sha256": V152_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V153_CACHE, _V153_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V153_CACHE is None or _V153_CACHE_ROOT != root:
        _V153_CACHE, _V153_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V153_CACHE)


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
        raise ValidationFailure("V153 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V153 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V153 {key} digest closure drift")
    predecessor = load_v152_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V153 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v152_snapshot(root)
    if generation.get("generation") != "product-orchestration-v153":
        raise ValidationFailure("V153 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V153 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V153 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v153"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V153 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V153 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V153 Wayland signature response-override recovery\n\n"
        "V153 preserves immutable V152 and all thirty-five consumed HOST_I attempts. "
        "The V152 attempt reached the exact second redirect for the frozen detached Wayland "
        "signature and rejected its eight-key response-override query as profile OTHER. V153 "
        "advances Native V43 to V44, recipe V29 to V30, registry V28 to V29, and the output "
        "roots. It preserves every acquisition row and authentication object. The producer "
        "accepts only the exact signature tuple, strict eight-key AWS SigV4 fields, exact "
        "optional signature filename, and exact application/octet-stream content type. The archive profile is unchanged. "
        "A future capture needs separate Product V153 authority and one fresh receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v153",
        "generation": "product-orchestration-v153",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v149",
        "generation": "product-orchestration-v153",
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
        "schema": "tetra.v1.roadmap.generation-closure.v148",
        "generation": "product-orchestration-v153",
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
        b"tetra-product-orchestration-v153\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v153",
        "manifest_version": 153,
        "generation": "product-orchestration-v153",
        "active": True,
        "predecessor": {"path": V152_POINTER, "sha256": V152_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V153 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V153 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V153 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V153 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V153 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v153-stage-", dir=root))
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
            raise ValidationFailure("published V153 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v153: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
