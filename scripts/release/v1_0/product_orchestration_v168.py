#!/usr/bin/env python3
"""Render Product V168 with the Native V59 live-bootstrap archive-root repair."""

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
    """The V168 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V167_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v167.py"
V167_POINTER = "docs/contracts/release/v1-authority-manifest.v167.json"
V167_POINTER_SHA256 = "290232faa1d0139e26c8414a7392bfae903b001d9c76d8f834b129077a04214b"
V167_SOURCE_COMMIT = "c8631f37ea4458a74f267af0e0e07d5f4fca7b2e"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_live_bootstrap_archive_root_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v59.md"
NATIVE_AUTHORITY_SHA256 = "cbf40d852e1354cbafbcb75dca02e88be61ef764f33c43436b93401791ad68d8"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v58/failed-attempts/"
    "HOST_I-V167-bace5c4c-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v58/diagnostics/"
    "live-bootstrap-archive-root-successor-v168.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v59.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v59_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v59_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v59_live_bootstrap_archive_root_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v59/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v59/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v45.json"
RECIPE_SHA256 = "ff6cb34a2221fadfff19bf15408d0be99388121906c3009174941f8599bfe930"
RECIPE_ID = "0658b0fbb9b2c2e7972ab47adf6266d3f61df5e72e411d9e85d346edc793b9a7"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v44.json"
REGISTRY_SHA256 = "2855e13318b9dc10ff9b376eeb52926d8a4c1d21c314947cff45b402cdbbc50d"
REGISTRY_ID = "88e098b7eb466dbc7477231626b646577ffaa45c234d65681988f1d2c508153b"
DESTINATION_SET_SHA256 = "fcc6ee233f416c97947488b395a78e17fa57626986d81b50f5da49a4cd6592bf"
ATTEMPT_ID = "HOST_I-V167-ATTEMPT-4f478918-c4c2-4f61-9685-c2ffe5601154"
CAPTURE_ATTEMPT_ID = "bace5c4cc42ee84dac21f65731d38ff1c312c2b2ecdba023b315eb872d273c27"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v168"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v168"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V167 = _load_module(V167_MODULE_PATH, "tetra_product_orchestration_v167_for_v168")
_BASE = _V167._BASE
_PHASE_PROJECTION = _V167._PHASE_PROJECTION
_DESCENDANTS = _V167._DESCENDANTS
V167_OUTPUT_ORDER = _V167.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V167.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v168.json",
    "docs/contracts/release/v1-roadmap-task-io.v168.json",
    "docs/contracts/release/v1-external-capabilities.v164.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v164.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v168.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v168.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v169.json",
    "docs/contracts/release/v1-roadmap-coverage.v168.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v164.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v168.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v164.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v163.json",
    "docs/plans/2026-08-29-tetra-v1-product-orchestration-v168-"
    "native-source-capture-live-bootstrap-archive-root-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v168.json",
    "docs/contracts/release/v1-authority-manifest.v168.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V168_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v168_native_source_capture_live_bootstrap_archive_root_"
    "successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V167.SOURCE_PATHS,
    V167_POINTER,
    "scripts/release/v1_0/product_orchestration_v168.py",
    "scripts/release/v1_0/validate-v1-roadmap-v168.py",
    V168_TEST_PATH,
    SUCCESSOR_PATH,
    FAILURE_PATH,
    DIAGNOSTIC_PATH,
    KIT_LAUNCHER_PATH,
    KIT_LAUNCHER_TEST_PATH,
    NATIVE_AUTHORITY_PATH,
    NATIVE_RENDERER_PATH,
    NATIVE_TEST_PATH,
    PRODUCER_PATH,
    "tools/cmd/capture-native-bootstrap-sources/derivation.go",
    "tools/cmd/capture-native-bootstrap-sources/expansion.go",
    PRODUCER_TEST_PATH,
    RECIPE_PATH,
    REGISTRY_PATH,
    RUNNER_PATH,
    RUNNER_TEST_PATH,
    "docs/contracts/release/native-bootstrap-recipe.v45.schema.json",
    "docs/contracts/release/native-command-source-registry.v44.schema.json",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/plan_algorithms.go",
    "tools/internal/nativebootstrapverify/plan_replay.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
))))
_PATH_REPLACEMENTS = dict(zip(V167_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V167_RECEIPT_CONSUMED", "V168_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V58_FAILURE_RECEIPT_ONLY", "V59_NEW_WRITE_ONLY"),
    (TASK_ID, "archive_path_resolution", "REPOSITORY_RELATIVE_PATH_WITH_UNSTRIPPED_ARCHIVE_ROOT", "EXACT_BOUND_ARCHIVE_ROOT_STRIPPED_FIRST"),
    (TASK_ID, "latest_capture_failure_class", "LIVE_BOOTSTRAP_MANIFEST_ABSENT", "BOUND_ARCHIVE_ROOT_SUCCESSOR"),
    (TASK_ID, "network_state", "LITERAL_CAPTURE_COMPLETED_PLAN_EXPANSION_FAILED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "recipe_registry_destination", "V58_RECIPE_V44_REGISTRY_V43", "V59_RECIPE_V45_REGISTRY_V44"),
    (TASK_ID, "source_and_network_authority", "LIVE_BOOTSTRAP_ARCHIVE_AND_MIRROR", "UNCHANGED"),
)))
JOURNAL = ".product-orchestration-v168-transaction.json"
_V167_CACHE: dict[str, Any] | None = None
_V167_CACHE_ROOT: Path | None = None
_V168_CACHE: dict[str, Any] | None = None
_V168_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V167._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v168-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V168 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V168 source path is invalid: {path}")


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
        ("product-orchestration-v167", "product-orchestration-v168"),
        ("tetra.v1.roadmap.task-graph.v167", "tetra.v1.roadmap.task-graph.v168"),
        ("tetra.v1.roadmap.task-io.v167", "tetra.v1.roadmap.task-io.v168"),
        ("tetra.v1.external-capabilities.v163", "tetra.v1.external-capabilities.v164"),
        ("tetra.v1.roadmap.evidence-contracts.v163", "tetra.v1.roadmap.evidence-contracts.v164"),
        ("tetra.v1.roadmap.proof-registry.v167", "tetra.v1.roadmap.proof-registry.v168"),
        ("tetra.v1.roadmap.proof-case-manifest.v167", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v167", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v168", "tetra.v1.roadmap.invalidation-dag.v169"),
        ("tetra.v1.roadmap.coverage.v167", "tetra.v1.roadmap.coverage.v168"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v163", "tetra.v1.roadmap.local-output-contract-catalog.v164"),
        ("tetra.v1.roadmap-authority-registry.v167", "tetra.v1.roadmap-authority-registry.v168"),
        ("tetra.v1.roadmap.output-content-registry.v163", "tetra.v1.roadmap.output-content-registry.v164"),
        ("tetra.v1.roadmap.generation-closure.v162", "tetra.v1.roadmap.generation-closure.v163"),
        ("tetra.v1.authority-manifest.v167", "tetra.v1.authority-manifest.v168"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v167_snapshot(root: Path) -> None:
    global _V167_CACHE, _V167_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V167_POINTER) != V167_POINTER_SHA256:
        raise ValidationFailure("immutable Product V167 predecessor drift")
    if _V167_CACHE is None or _V167_CACHE_ROOT != root:
        manifest = json.loads((root / V167_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v167"
            or manifest.get("manifest_version") != 167
            or manifest.get("content_row_count") != len(V167_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V167 manifest shape drift")
        expected_paths = list(V167_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V167 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V167 content drift: {row['path']}")
        generation = _V167.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V167 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V167 proof closure drift")
        _V167_CACHE, _V167_CACHE_ROOT = generation, root


def load_v167_generation(root: Path) -> dict[str, Any]:
    validate_v167_snapshot(root)
    if _V167_CACHE is None:
        raise ValidationFailure("validated Product V167 predecessor is absent")
    return copy.deepcopy(_V167_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-live-bootstrap-archive-root-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-LIVE-BOOTSTRAP-ARCHIVE-ROOT-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V167_POINTER}",
        f"predecessor_sha256={V167_POINTER_SHA256}",
        f"predecessor_source_commit={V167_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        f"latest_failed_capture_attempt={CAPTURE_ATTEMPT_ID}",
        "latest_failed_attempt_class=CAPTURE_PLAN_EXPANSION_MISMATCH",
        "latest_failed_attempt_analysis=AUTHENTICATED_GITHUB_ARCHIVE_ROOT_WAS_NOT_STRIPPED_BEFORE_REPOSITORY_RELATIVE_MANIFEST_LOOKUP",
        "latest_failed_attempt_network=LITERAL_CAPTURE_COMPLETED_PLAN_EXPANSION_FAILED",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS",
        "live_bootstrap_source_id=SL-LIVE-BOOTSTRAP-9A268C4C",
        "live_bootstrap_archive_bytes=627054",
        "live_bootstrap_archive_sha256=382fc4f0b4fc6617935c6173f82260e7a705332d6e825200be90f1fa81116214",
        "live_bootstrap_archive_regular_files=734",
        "live_bootstrap_archive_root=live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4",
        "live_bootstrap_manifest_path=steps/manifest",
        "live_bootstrap_manifest_archive_path=live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4/steps/manifest",
        f"latest_failed_attempt_evidence={FAILURE_PATH}",
        f"latest_failed_attempt_evidence_sha256={_digest(ROOT / FAILURE_PATH)}",
        f"repair_diagnostic={DIAGNOSTIC_PATH}",
        f"repair_diagnostic_sha256={_digest(ROOT / DIAGNOSTIC_PATH)}",
        "repair_diagnostic_evidence_class=EXACT_PRESERVED_ARCHIVE_INVENTORY_AND_FOCUSED_OFFLINE_REPLAY",
        f"native_authority={NATIVE_AUTHORITY_PATH}",
        f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        f"capture_producer={PRODUCER_PATH}",
        f"capture_producer_sha256={_digest(ROOT / PRODUCER_PATH)}",
        "archive_root_authority_change=ADD_EXACT_BOUND_ROOT_TO_ACTIVE_LIVE_BOOTSTRAP_RULE",
        "archive_root_resolution=STRIP_EXACT_BOUND_ROOT_BEFORE_REPOSITORY_RELATIVE_LOOKUP",
        "archive_root_negative_policy=REJECT_INVALID_OUTSIDE_COLLIDING_OR_EMPTY_ROOT",
        "generic_prefix_inference=FORBIDDEN",
        "focused_offline_replay=283_ROWS_THROUGH_GCC_10_5_0",
        "network_authority_change=NONE",
        "payload_authority_change=NONE_LIVE_BOOTSTRAP_ARCHIVE_BYTES_AND_DIGEST_UNCHANGED",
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
        "native_authority_change=V59_EXACT_LIVE_BOOTSTRAP_ARCHIVE_ROOT_RULE_ONLY",
        "recipe_registry_destination_change=V58_V44_V43_TO_V59_V45_V44",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V168_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture live-bootstrap archive-root successor\n\n"
        "Product V168 preserves immutable Product V167 and all fifty consumed "
        "HOST_I attempts. The V167 capture acquired the literal source set and then failed closed with "
        "CAPTURE_PLAN_EXPANSION_MISMATCH because the live-bootstrap manifest lookup omitted the "
        "authenticated GitHub archive root. The response set and CAS stayed empty. The exact preserved "
        "627054-byte archive has SHA-256 382fc4f0b4fc6617935c6173f82260e7a705332d6e825200be90f1fa81116214. "
        "All 734 regular files are below live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4, "
        "including its steps/manifest. "
        "The V167 capability receipt is permanently consumed. No retry is permitted.\n\n"
        "Native V59 binds that exact archive root in the live-bootstrap derivation rule and strips it before "
        "resolving repository-relative manifest and step paths. It rejects every member outside the root and "
        "does not infer an arbitrary prefix. A focused offline replay of the exact preserved archive derived "
        "283 rows through gcc-10.5.0. The literal source rows, archive bytes and digest, mirror, cut step, "
        "network, redirect, signer, and payload policies stay unchanged. Native V58 stays immutable and "
        "historical. Recipe V45 and registry V44 preserve every other V58 tuple. Every mismatch remains fail "
        "closed. A future Intel attempt "
        "needs separate Product V168 authority and one fresh independently verified "
        "non-fixture receipt. AMD still waits for Intel success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_LIVE_BOOTSTRAP_ARCHIVE_ROOT_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_LIVE_BOOTSTRAP_ARCHIVE_ROOT_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_LIVE_BOOTSTRAP_ARCHIVE_ROOT_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_LIVE_BOOTSTRAP_ARCHIVE_ROOT_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V168 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V168 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or failure.get("authority_generation") != "product-orchestration-v167"
        or failure.get("source_commit") != V167_SOURCE_COMMIT
        or failure.get("authority_manifest_sha256") != V167_POINTER_SHA256
        or failure.get("failure_class") != "RUST_SOURCE_IDENTITY_MISMATCH"
        or failure.get("analyzed_failure_kind")
        != "LIVE_BOOTSTRAP_EXPANSION_MANIFEST_ABSENT_AFTER_CAPTURE"
        or failure.get("failure_message")
        != "CAPTURE_PLAN_EXPANSION_MISMATCH: live-bootstrap manifest absent"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("capture_output_created") is not True
        or failure.get("amd_capture_started") is not False
        or failure.get("cas_regular_file_count") != 0
        or failure.get("response_set_bytes") != 0
        or failure.get("source_url_observed") is not False
        or failure.get("query_values_recorded") is not False
        or failure.get("payload_bytes_recorded") is not False
        or failure.get("network_capture_started_inferred_from_failure_path") is not True
        or failure.get("transport_connection_established_inferred_from_failure_path") is not True
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V167 live-bootstrap failed-attempt evidence drift")
    archive = diagnostic.get("preserved_archive", {})
    root_cause = diagnostic.get("root_cause", {})
    successor = diagnostic.get("selected_successor", {})
    validation = diagnostic.get("validation", {})
    archive_root = "live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4"
    if (
        diagnostic.get("schema")
        != "tetra.v1.native-source-capture-live-bootstrap-archive-root-successor-diagnosis.v1"
        or diagnostic.get("observed_failure", {}).get("capture_attempt_id")
        != CAPTURE_ATTEMPT_ID
        or diagnostic.get("observed_failure", {}).get("failure_evidence_sha256")
        != _digest(root / FAILURE_PATH)
        or diagnostic.get("observed_failure", {}).get("receipt_consumed") is not True
        or archive.get("archive_bytes") != 627054
        or archive.get("archive_sha256")
        != "382fc4f0b4fc6617935c6173f82260e7a705332d6e825200be90f1fa81116214"
        or archive.get("regular_file_count") != 734
        or archive.get("single_archive_root") != archive_root
        or archive.get("manifest_archive_path") != archive_root + "/steps/manifest"
        or root_cause.get("confirmed")
        != "GITHUB_SOURCE_ARCHIVE_MEMBERS_RETAIN_THE_AUTHENTICATED_COMMIT_ROOT_WHILE_THE_DERIVATION_RULE_RESOLVED_REPOSITORY_RELATIVE_STEPS_MANIFEST_WITHOUT_STRIPPING_A_BOUND_ROOT"
        or root_cause.get("manifest_path_authority") != "steps/manifest"
        or root_cause.get("safe_generic_prefix_inference") is not False
        or successor.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V59"
        or successor.get("archive_root") != archive_root
        or successor.get("implementation")
        != "EXACT_AUTHORITY_BOUND_ARCHIVE_ROOT_STRIPPING_BEFORE_LIVE_BOOTSTRAP_DERIVATION"
        or successor.get("literal_source_rows_changed") is not False
        or successor.get("repository_source_url_or_path_changed") is not False
        or successor.get("repository_source_bytes_or_digest_changed") is not False
        or successor.get("network_policy_changed") is not False
        or successor.get("new_capture_required") is not True
        or validation.get("focused_offline_replay_passed") is not True
        or validation.get("derived_source_row_count") != 283
        or validation.get("last_derived_step") != "gcc-10.5.0"
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V168 live-bootstrap archive-root diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v59_for_v168")
    rendered = launcher.render_run_site().decode()
    rendered_package = launcher.render_package_evidence().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or INTEL_OUTPUT not in rendered_package or AMD_OUTPUT not in rendered_package
        or "tetra-v168-$site-evidence.tar.gz" not in rendered_package
        or "native-toolchain-v58/source-intel" in rendered
        or "native-toolchain-v58/source-amd" in rendered
        or "native-toolchain-v58/" in rendered_package
    ):
        raise ValidationFailure("V168 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    derivation = (root / "tools/cmd/capture-native-bootstrap-sources/derivation.go").read_text()
    renderer = (root / NATIVE_RENDERER_PATH).read_text()
    verifier = (root / "tools/internal/nativebootstrapverify/verify.go").read_text()
    if (
        'decisionID              = "TD-010F-A8-PRODUCT-CAPSULE-V59"' not in producer
        or "contract.ValidateExecutableRecipeV45" not in producer
        or "contract.ValidateExecutableRecipeV44" not in producer
        or 'required = append(required, "archive_root")' not in producer
        or "stripArchiveRoot" not in derivation
        or archive_root not in derivation
        or "archive member outside bound root" not in derivation
    ):
        raise ValidationFailure("V168 live-bootstrap producer drift")
    if (
        'DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V59"' not in renderer
        or 'PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V58"' not in renderer
        or "native-bootstrap-recipe.v45" not in renderer
        or "native-command-source-registry.v44" not in renderer
        or '"archive_root=" + LIVE_BOOTSTRAP_ARCHIVE_ROOT' not in renderer
        or archive_root not in renderer
    ):
        raise ValidationFailure("V168 Native V59 renderer drift")
    if (
        '"TD-010F-A8-PRODUCT-CAPSULE-V59"' not in verifier
        or '"TD-010F-A8-PRODUCT-CAPSULE-V58"' not in verifier
        or "contract.ValidateExecutableRecipeV45" not in verifier
        or "stripArchiveRoot" not in (root / "tools/internal/nativebootstrapverify/plan_algorithms.go").read_text()
    ):
        raise ValidationFailure("V168 Native V59 pair verifier drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V168 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V168 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V168 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v168"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V59",
        "integration_state": "ACTIVE_V59_LIVE_BOOTSTRAP_ARCHIVE_ROOT_AUTHORITY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v168",
        "task_io": "tetra.v1.roadmap.task-io.v168",
        "capabilities": "tetra.v1.external-capabilities.v164",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v164",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v168",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v168",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v164",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v168"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All fifty preserved HOST_I failures include the consumed V167 live-bootstrap "
        "plan-expansion failure; every receipt is permanently consumed and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V167 Intel receipt is consumed. A future Product V168 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V59 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V167 failure preserves CAPTURE_PLAN_EXPANSION_MISMATCH, the exact live-bootstrap "
        "manifest-absent diagnostic, direct exit status and timestamps, the empty response set and CAS, "
        "receipt consumption, no retry, and no AMD capture. The exact preserved archive inventory binds "
        "627054 bytes, SHA-256 382fc4f0, 734 regular files, one authenticated root, and the rooted manifest."
    ))
    task["evidence_requirements"] = requirements
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    for path in (
        FAILURE_PATH, DIAGNOSTIC_PATH, NATIVE_AUTHORITY_PATH, NATIVE_RENDERER_PATH,
        NATIVE_TEST_PATH, PRODUCER_PATH, PRODUCER_TEST_PATH, RECIPE_PATH, REGISTRY_PATH,
        KIT_LAUNCHER_PATH, KIT_LAUNCHER_TEST_PATH, RUNNER_PATH, RUNNER_TEST_PATH,
        "tools/cmd/capture-native-bootstrap-sources/derivation.go",
        "tools/internal/nativebootstrapverify/plan_algorithms.go",
        "tools/internal/nativebootstrapverify/plan_replay.go",
    ):
        marker = "G:" + path
        if marker not in detail["files"]:
            detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume the exact Native V59 recipe V45, command registry V44, and destination set. Preserve "
        "all fifty consumed HOST_I attempts. Bind the exact authenticated live-bootstrap archive root "
        "live-bootstrap-9a268c4c39cae952b268bc86da342be2175f03d4 in the active derivation rule. "
        "Strip it before repository-relative manifest and step resolution. Reject any invalid root, member "
        "outside the root, stripping collision, empty root, or missing manifest. Do not infer an arbitrary "
        "prefix. Keep all literal source rows, archive bytes and digest, mirror, cut step, network policy, "
        "and redirects unchanged. Preserve Native V58 and all earlier historical replays. Build every "
        "successor kit with the repository-owned V59 launcher renderer and verify its exact bytes before "
        "receipt issuance. The current task permits no capture. A future task needs separate authority and "
        "one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. Do not mutate "
        "historical recipes. Do not infer or accept an arbitrary archive prefix. Do not change the "
        "live-bootstrap archive URL, bytes, digest, mirror, cut step, network, redirect, signer, or payload "
        "authority. Do not weaken path, derivation, or source validation. Do not use a fixture, proxy, "
        "credential, repository mount, ambient trust root, or retry. Do not start AMD before Intel succeeds. "
        "Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V59 launcher, uses the V59 "
        "Intel root accepted by the active runner, and binds a fresh receipt. The authenticated archive root "
        "must resolve the repository-relative live-bootstrap manifest and derive the bounded source closure. "
        "Every outside-root or mismatched-root case must remain fail closed. Native V58 remains historical. "
        "The V167 failure remains sealed and every negative remains fail closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V167 "
        "live-bootstrap plan-expansion failure consumed its receipt; the current task allowance is exhausted; "
        "any future Product V168 Intel capture requires separate authority and one fresh independently "
        "verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V59 renderer "
        "and select only the exact active V59 site output root; the receipt must bind recipe V45, "
        "registry V44, and the V59 destination set"
    )
    if "live-bootstrap-archive-root-unbound" not in capability["invalidation"]:
        capability["invalidation"].append("live-bootstrap-archive-root-unbound")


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
        "generation": "product-orchestration-v168",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_LIVE_BOOTSTRAP_ARCHIVE_ROOT_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V167_LIVE_BOOTSTRAP_MANIFEST_LOOKUP_OMITTED_AUTHENTICATED_ARCHIVE_ROOT",
        "observed_failure_codes": ["CAPTURE_PLAN_EXPANSION_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": CAPTURE_ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "CAPTURE_PLAN_EXPANSION_MISMATCH",
        "latest_failed_attempt_analysis": "BOUND_GITHUB_ARCHIVE_ROOT_REQUIRED_BEFORE_REPOSITORY_RELATIVE_PATH_LOOKUP",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "LITERAL_CAPTURE_COMPLETED_PLAN_EXPANSION_FAILED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "LIVE_BOOTSTRAP_ARCHIVE_BYTES_AND_DIGEST_CAPTURED_BEFORE_EXPANSION_FAILURE",
        "latest_failed_attempt_source_archive_state": "UNCHANGED_LIVE_BOOTSTRAP_ARCHIVE_AUTHORITY",
        "latest_failed_attempt_derivation_state": "MANIFEST_PRESENT_UNDER_AUTHENTICATED_ARCHIVE_ROOT_BUT_REPOSITORY_RELATIVE_LOOKUP_UNROOTED",
        "failed_attempt_receipt_state": "ALL_FIFTY_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:deriveLiveBootstrapClosure"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V167_SOURCE_COMMIT,
        "predecessor_authority_sha256": V167_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "STRIP_EXACT_BOUND_LIVE_BOOTSTRAP_ARCHIVE_ROOT_BEFORE_REPOSITORY_RELATIVE_DERIVATION",
        "producer_change": "ADVANCE_NATIVE_V58_TO_V59_EXACT_LIVE_BOOTSTRAP_ARCHIVE_ROOT_SUCCESSOR",
        "recipe_change": "ADD_EXACT_ARCHIVE_ROOT_PARAMETER_RECIPE_V44_TO_V45_REGISTRY_V43_TO_V44",
        "producer_acceptance_change": "REJECT_INVALID_OUTSIDE_COLLIDING_EMPTY_OR_MISMATCHED_ARCHIVE_ROOT",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V59_ACTIVE_WITH_V58_AND_EARLIER_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "exact_v167_live_bootstrap_manifest_absent_failure_preserved",
            "receipt_consumed_after_network_capture",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "live_bootstrap_archive_bytes_and_sha256_binding",
            "single_authenticated_archive_root_binding",
            "rooted_manifest_path_binding",
            "repository_relative_manifest_authority_preserved",
            "exact_archive_root_parameter",
            "outside_root_member_rejection",
            "archive_root_stripping_collision_rejection",
            "invalid_or_empty_archive_root_rejection",
            "generic_archive_prefix_inference_forbidden",
            "focused_exact_archive_offline_replay_283_rows",
            "no_source_url_recorded",
            "no_query_value_recorded",
            "no_payload_byte_recorded",
            "all_literal_v58_acquisition_and_acceptance_unchanged",
            "historical_v58_and_earlier_replay",
            "single_live_bootstrap_derivation_rule_successor",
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
    generation = _replace(copy.deepcopy(load_v167_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V168 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v169",
        "generation": "product-orchestration-v168",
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
        "predecessor_authority_sha256": V167_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V168_CACHE, _V168_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V168_CACHE is None or _V168_CACHE_ROOT != root:
        _V168_CACHE, _V168_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V168_CACHE)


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
        raise ValidationFailure("V168 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V168 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V168 {key} digest closure drift")
    predecessor = load_v167_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V168 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v167_snapshot(root)
    if generation.get("generation") != "product-orchestration-v168":
        raise ValidationFailure("V168 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V168 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V168 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v168"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V168 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V168 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V168 live-bootstrap archive-root repair\n\n"
        "V168 preserves immutable V167 and all fifty consumed HOST_I attempts. The V167 capture "
        "captured the literal sources and then failed closed with CAPTURE_PLAN_EXPANSION_MISMATCH because "
        "the live-bootstrap manifest lookup omitted the authenticated GitHub archive root. Its empty response "
        "set and CAS are sealed. The exact preserved archive binds 627054 bytes, SHA-256 382fc4f0, 734 regular "
        "files, one exact archive root, and the rooted steps/manifest. V168 advances Native V58 to V59, recipe "
        "V44 to V45, registry V43 to V44, and the output roots. It binds and strips the exact archive root "
        "before repository-relative derivation. It rejects any outside-root, invalid, colliding, or empty root "
        "and does not infer an arbitrary prefix. A focused offline replay derived 283 rows through gcc-10.5.0. "
        "The literal rows, source archive, mirror, network, redirects, signer, and payload authority stay unchanged. Native "
        "V58 stays historical. A future capture needs separate Product V168 authority and one fresh receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v168",
        "generation": "product-orchestration-v168",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v164",
        "generation": "product-orchestration-v168",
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
        "schema": "tetra.v1.roadmap.generation-closure.v163",
        "generation": "product-orchestration-v168",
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
        b"tetra-product-orchestration-v168\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v168",
        "manifest_version": 168,
        "generation": "product-orchestration-v168",
        "active": True,
        "predecessor": {"path": V167_POINTER, "sha256": V167_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V168 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V168 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V168 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V168 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V168 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v168-stage-", dir=root))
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
            raise ValidationFailure("published V168 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v168: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
