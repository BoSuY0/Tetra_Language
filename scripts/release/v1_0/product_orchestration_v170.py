#!/usr/bin/env python3
"""Render Product V170 with the Native V61 Debian transport-alias repair."""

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
    """The V170 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V169_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v169.py"
V169_POINTER = "docs/contracts/release/v1-authority-manifest.v169.json"
V169_POINTER_SHA256 = "dc1a68b232efc065af59542139d17998c3063120c415c0a33621660da1556f1b"
V169_SOURCE_COMMIT = "e1addf442f02acac0439c84a88a49452cd9cbf1f"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_derived_debian_transport_alias_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v61.md"
NATIVE_AUTHORITY_SHA256 = "fa3d10d24f05db67820fdef23e23564045e8a38e6e58072732ae98f80f901e9d"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v60/failed-attempts/"
    "HOST_I-V169-2f367ce6-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v60/diagnostics/"
    "derived-debian-transport-alias-successor-v170.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v61.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v61_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v61_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v61_derived_debian_transport_alias_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v61/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v61/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v47.json"
RECIPE_SHA256 = "cbeafb7e31a9264ec37c9730fb3328851d83a67a292dad26c70bb96419c17fa1"
RECIPE_ID = "fc8af3bba87de1a0b07f91d7729707ccf94563294045bcd58c38ca1c68d40f6c"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v46.json"
REGISTRY_SHA256 = "62a08ca9b5afee7779015641f067ed87731e6e6bba0877226be72a7311782278"
REGISTRY_ID = "2175b0751f1291f589d614a78c7b68aa2792a607159d1b4d9dba5871268dc64f"
DESTINATION_SET_SHA256 = "b3f300a83d9349c0cccff3a8150a0fa0afcea3eb16f5e9bc7d2d936f3bc7e270"
ATTEMPT_ID = "HOST_I-V169-ATTEMPT-2f367ce6-ff42-4caa-bcf4-93e036131f58"
CAPTURE_ATTEMPT_ID = "789bc6cedd112bfce95a6bb2715c0b9f875d957547b3fc95d6acb5420a24bf9c"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v170"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v170"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V169 = _load_module(V169_MODULE_PATH, "tetra_product_orchestration_v169_for_v170")
_BASE = _V169._BASE
_PHASE_PROJECTION = _V169._PHASE_PROJECTION
_DESCENDANTS = _V169._DESCENDANTS
V169_OUTPUT_ORDER = _V169.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V169.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v170.json",
    "docs/contracts/release/v1-roadmap-task-io.v170.json",
    "docs/contracts/release/v1-external-capabilities.v166.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v166.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v170.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v170.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v171.json",
    "docs/contracts/release/v1-roadmap-coverage.v170.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v166.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v170.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v166.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v165.json",
    "docs/plans/2026-08-29-tetra-v1-product-orchestration-v170-"
    "native-source-capture-derived-debian-transport-alias-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v170.json",
    "docs/contracts/release/v1-authority-manifest.v170.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V170_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v170_native_source_capture_derived_debian_transport_"
    "alias_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V169.SOURCE_PATHS,
    V169_POINTER,
    "scripts/release/v1_0/product_orchestration_v170.py",
    "scripts/release/v1_0/validate-v1-roadmap-v170.py",
    V170_TEST_PATH,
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
    "docs/contracts/release/native-bootstrap-recipe.v47.schema.json",
    "docs/contracts/release/native-command-source-registry.v46.schema.json",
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
_PATH_REPLACEMENTS = dict(zip(V169_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V169_RECEIPT_CONSUMED", "V170_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V60_FAILURE_RECEIPT_ONLY", "V61_NEW_WRITE_ONLY"),
    (TASK_ID, "derived_debian_transport", "CONTENT_DIGEST_ALIAS_REJECTED", "PER_DESCRIPTOR_VERIFIED_TRANSPORT_BEFORE_CONTENT_DEDUPLICATION"),
    (TASK_ID, "latest_capture_failure_class", "CAPTURE_PLAN_EXPANSION_MISMATCH", "DERIVED_DEBIAN_TRANSPORT_ALIAS_SUCCESSOR"),
    (TASK_ID, "network_state", "PLAN_EXPANSION_REJECTED_BEFORE_DERIVED_TRANSPORT", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "recipe_registry_destination", "V60_RECIPE_V46_REGISTRY_V45", "V61_RECIPE_V47_REGISTRY_V46"),
    (TASK_ID, "source_and_network_authority", "SIGNED_DEBIAN_INDEX_PATH_SIZE_SHA256", "UNCHANGED"),
)))
JOURNAL = ".product-orchestration-v170-transaction.json"
_V169_CACHE: dict[str, Any] | None = None
_V169_CACHE_ROOT: Path | None = None
_V170_CACHE: dict[str, Any] | None = None
_V170_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V169._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v170-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V170 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V170 source path is invalid: {path}")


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
        ("product-orchestration-v169", "product-orchestration-v170"),
        ("tetra.v1.roadmap.task-graph.v169", "tetra.v1.roadmap.task-graph.v170"),
        ("tetra.v1.roadmap.task-io.v169", "tetra.v1.roadmap.task-io.v170"),
        ("tetra.v1.external-capabilities.v165", "tetra.v1.external-capabilities.v166"),
        ("tetra.v1.roadmap.evidence-contracts.v165", "tetra.v1.roadmap.evidence-contracts.v166"),
        ("tetra.v1.roadmap.proof-registry.v169", "tetra.v1.roadmap.proof-registry.v170"),
        ("tetra.v1.roadmap.proof-case-manifest.v169", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v169", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v170", "tetra.v1.roadmap.invalidation-dag.v171"),
        ("tetra.v1.roadmap.coverage.v169", "tetra.v1.roadmap.coverage.v170"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v165", "tetra.v1.roadmap.local-output-contract-catalog.v166"),
        ("tetra.v1.roadmap-authority-registry.v169", "tetra.v1.roadmap-authority-registry.v170"),
        ("tetra.v1.roadmap.output-content-registry.v165", "tetra.v1.roadmap.output-content-registry.v166"),
        ("tetra.v1.roadmap.generation-closure.v164", "tetra.v1.roadmap.generation-closure.v165"),
        ("tetra.v1.authority-manifest.v169", "tetra.v1.authority-manifest.v170"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v169_snapshot(root: Path) -> None:
    global _V169_CACHE, _V169_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V169_POINTER) != V169_POINTER_SHA256:
        raise ValidationFailure("immutable Product V169 predecessor drift")
    if _V169_CACHE is None or _V169_CACHE_ROOT != root:
        manifest = json.loads((root / V169_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v169"
            or manifest.get("manifest_version") != 169
            or manifest.get("content_row_count") != len(V169_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V169 manifest shape drift")
        expected_paths = list(V169_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V169 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V169 content drift: {row['path']}")
        generation = _V169.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V169 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V169 proof closure drift")
        _V169_CACHE, _V169_CACHE_ROOT = generation, root


def load_v169_generation(root: Path) -> dict[str, Any]:
    validate_v169_snapshot(root)
    if _V169_CACHE is None:
        raise ValidationFailure("validated Product V169 predecessor is absent")
    return copy.deepcopy(_V169_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-derived-debian-transport-alias-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-DERIVED-DEBIAN-TRANSPORT-ALIAS-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V169_POINTER}",
        f"predecessor_sha256={V169_POINTER_SHA256}",
        f"predecessor_source_commit={V169_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        f"latest_failed_capture_attempt={CAPTURE_ATTEMPT_ID}",
        "latest_failed_attempt_class=RUST_SOURCE_IDENTITY_MISMATCH",
        "latest_failed_attempt_message=CAPTURE_PLAN_EXPANSION_MISMATCH_DERIVED_DEBIAN_DIGEST_IS_NOT_TRANSPORT_UNIQUE",
        "latest_failed_attempt_analysis=CONTENT_DIGEST_IDENTITY_WAS_INCORRECTLY_TREATED_AS_TRANSPORT_IDENTITY",
        "latest_failed_attempt_network=PLAN_EXPANSION_REJECTED_BEFORE_DERIVED_TRANSPORT_EVIDENCE",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS",
        "failed_alias_source_identity=UNKNOWN_FROM_SEALED_FAILURE",
        "package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1",
        "per_descriptor_transport=REQUIRED_BEFORE_CONTENT_DEDUPLICATION",
        "per_descriptor_redirect_row=REQUIRED",
        "per_descriptor_transport_observation=REQUIRED",
        "terminal_payload=EXACT_SIGNED_INDEX_SIZE_AND_SHA256_REQUIRED",
        "duplicate_temporary_stage=CLOSED_AFTER_VERIFIED_ALIAS",
        "cas_content_deduplication=PRESERVED",
        "aggregate_accounting=UNIQUE_CONTENT_BYTES_ONLY",
        f"latest_failed_attempt_evidence={FAILURE_PATH}",
        f"latest_failed_attempt_evidence_sha256={_digest(ROOT / FAILURE_PATH)}",
        f"repair_diagnostic={DIAGNOSTIC_PATH}",
        f"repair_diagnostic_sha256={_digest(ROOT / DIAGNOSTIC_PATH)}",
        "repair_diagnostic_evidence_class=SEALED_FAILURE_PLUS_V60_MATERIALIZATION_CONTROL_FLOW_AND_SIGNED_DEBIAN_ROW_AUTHORITY",
        f"native_authority={NATIVE_AUTHORITY_PATH}",
        f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        f"capture_producer={PRODUCER_PATH}",
        f"capture_producer_sha256={_digest(ROOT / PRODUCER_PATH)}",
        "derived_debian_transport_change=DOWNLOAD_VERIFY_AND_RECORD_EACH_DESCRIPTOR_BEFORE_CONTENT_STAGE_REUSE",
        "derived_debian_content_reuse=ONLY_AFTER_SIGNED_SIZE_AND_SHA256_VERIFICATION",
        "derived_debian_replay=UNCHANGED_SOURCE_DISJOINT_PER_ROW_CANONICAL_COMPARE",
        "generic_redirect_following=FORBIDDEN",
        "network_authority_change=NONE",
        "payload_authority_change=NONE_SIGNED_DEBIAN_INDEX_PATH_SIZE_AND_SHA256_UNCHANGED",
        "source_url_recording=SANITIZED_IDENTITY_ONLY",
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
        "native_authority_change=V61_PER_DESCRIPTOR_DERIVED_DEBIAN_TRANSPORT_BEFORE_CONTENT_DEDUPLICATION",
        "recipe_registry_destination_change=V60_V46_V45_TO_V61_V47_V46",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V170_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture derived Debian transport alias successor\n\n"
        "Product V170 preserves immutable Product V169 and all fifty-two consumed HOST_I attempts. "
        "The V169 capture failed closed during plan expansion because Native V60 rejected a derived Debian "
        "descriptor when its signed content SHA-256 already existed in the content-stage map. The response "
        "set and CAS stayed empty. The V169 capability receipt is permanently consumed. No retry is permitted.\n\n"
        "Native V61 removes the invalid content-digest-is-transport-identity assumption. It runs each derived "
        "Debian descriptor's exact bounded transport, records its redirect and terminal observation, and verifies "
        "the signed-index byte size and SHA-256 before it reuses an existing content stage. A verified alias closes "
        "its duplicate anonymous temporary stage. Unique CAS bytes count once. Generic redirects remain forbidden. "
        "The source-disjoint verifier already replays and compares each canonical derived row, so its behavior does "
        "not change. All literal rows, derivation rules, source, network, signer, and payload policies stay unchanged. "
        "Native V60 stays immutable and historical. Recipe V47 and registry V46 preserve every other V60 tuple. "
        "Every mismatch remains fail closed. A future Intel attempt needs separate Product V170 authority and one fresh independently verified "
        "non-fixture receipt. AMD still waits for Intel success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_DERIVED_DEBIAN_TRANSPORT_ALIAS_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_DERIVED_DEBIAN_TRANSPORT_ALIAS_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_DERIVED_DEBIAN_TRANSPORT_ALIAS_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_DERIVED_DEBIAN_TRANSPORT_ALIAS_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V170 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V170 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or failure.get("authority_generation") != "product-orchestration-v169"
        or failure.get("source_commit") != V169_SOURCE_COMMIT
        or failure.get("authority_manifest_sha256") != V169_POINTER_SHA256
        or failure.get("failure_class") != "RUST_SOURCE_IDENTITY_MISMATCH"
        or failure.get("analyzed_failure_kind")
        != "DERIVED_DEBIAN_DIGEST_TRANSPORT_ALIAS_REJECTED"
        or failure.get("failure_message")
        != "CAPTURE_PLAN_EXPANSION_MISMATCH: derived Debian digest is not transport-unique"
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
        raise ValidationFailure("V169 derived Debian transport-alias failed-attempt evidence drift")
    root_cause = diagnostic.get("root_cause", {})
    successor = diagnostic.get("selected_successor", {})
    observed = diagnostic.get("observed_failure", {})
    if (
        diagnostic.get("schema")
        != "tetra.v1.native-source-capture-derived-debian-transport-alias-successor-diagnosis.v1"
        or observed.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or observed.get("failure_evidence_sha256") != _digest(root / FAILURE_PATH)
        or observed.get("receipt_consumed") is not True
        or observed.get("response_set_bytes") != 0
        or observed.get("cas_regular_file_count") != 0
        or observed.get("exact_alias_source_identity_preserved") is not False
        or root_cause.get("safe_generic_redirect_following") is not False
        or root_cause.get("safe_skip_of_aliased_transport") is not False
        or root_cause.get("content_deduplication_safe_only_after_transport_proof") is not True
        or root_cause.get("invalid_assumption")
        != "CONTENT_DIGEST_UNIQUENESS_IMPLIES_TRANSPORT_IDENTITY_UNIQUENESS"
        or root_cause.get("signed_index_authority")
        != "EACH_DERIVED_DESCRIPTOR_BINDS_INITIAL_PATH_EXACT_SIZE_AND_SHA256"
        or successor.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V61"
        or successor.get("package_redirect_policy")
        != "EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1"
        or successor.get("implementation")
        != "DOWNLOAD_AND_VERIFY_EACH_DERIVED_DEBIAN_DESCRIPTOR_THEN_DEDUPLICATE_ONLY_THE_VERIFIED_CONTENT_STAGE"
        or successor.get("per_descriptor_redirect_row") is not True
        or successor.get("per_descriptor_transport_observation") is not True
        or successor.get("terminal_signed_size_and_sha256_revalidation") is not True
        or successor.get("duplicate_temporary_stage_closed") is not True
        or successor.get("cas_content_deduplication_preserved") is not True
        or successor.get("unique_content_aggregate_accounting_preserved") is not True
        or successor.get("literal_source_rows_changed") is not False
        or successor.get("signed_debian_index_bytes_or_digest_changed") is not False
        or successor.get("snapshot_origin_or_prefix_changed") is not False
        or successor.get("network_policy_changed") is not False
        or successor.get("new_capture_required") is not True
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V170 derived Debian transport-alias diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v61_for_v170")
    rendered = launcher.render_run_site().decode()
    rendered_package = launcher.render_package_evidence().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or INTEL_OUTPUT not in rendered_package or AMD_OUTPUT not in rendered_package
        or "tetra-v170-$site-evidence.tar.gz" not in rendered_package
        or "native-toolchain-v60/source-intel" in rendered
        or "native-toolchain-v60/source-amd" in rendered
        or "native-toolchain-v60/" in rendered_package
    ):
        raise ValidationFailure("V170 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    expansion = (root / "tools/cmd/capture-native-bootstrap-sources/expansion.go").read_text()
    renderer = (root / NATIVE_RENDERER_PATH).read_text()
    verifier = (root / "tools/internal/nativebootstrapverify/verify.go").read_text()
    replay = (root / "tools/internal/nativebootstrapverify/plan_replay.go").read_text()
    if (
        'decisionID              = "TD-010F-A8-PRODUCT-CAPSULE-V61"' not in producer
        or "contract.ValidateExecutableRecipeV47" not in producer
        or "contract.ValidateExecutableRecipeV46" not in producer
        or "downloadDerivedDebianSnapshotExpected" not in expansion
        or "reconcileDerivedDebianStage" not in expansion
        or "derived Debian digest is not transport-unique" in expansion
    ):
        raise ValidationFailure("V170 derived Debian transport-alias producer drift")
    if (
        'DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V61"' not in renderer
        or 'PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V60"' not in renderer
        or "native-bootstrap-recipe.v47" not in renderer
        or "native-command-source-registry.v46" not in renderer
    ):
        raise ValidationFailure("V170 Native V61 renderer drift")
    if (
        '"TD-010F-A8-PRODUCT-CAPSULE-V61"' not in verifier
        or '"TD-010F-A8-PRODUCT-CAPSULE-V60"' not in verifier
        or "contract.ValidateExecutableRecipeV47" not in verifier
        or "replayDerivedDebianSnapshotRedirect" not in replay
    ):
        raise ValidationFailure("V170 Native V61 pair verifier drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V170 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V170 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V170 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v170"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V61",
        "integration_state": "ACTIVE_V61_DERIVED_DEBIAN_TRANSPORT_ALIAS_AUTHORITY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v170",
        "task_io": "tetra.v1.roadmap.task-io.v170",
        "capabilities": "tetra.v1.external-capabilities.v166",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v166",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v170",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v170",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v166",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v170"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All fifty-two preserved HOST_I failures include the consumed V169 derived Debian transport-alias "
        "failure; every receipt is permanently consumed and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V169 Intel receipt is consumed. A future Product V170 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V61 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V169 failure preserves RUST_SOURCE_IDENTITY_MISMATCH and the exact plan-expansion diagnostic, "
        "direct exit status and timestamps, the empty response set and CAS, receipt consumption, no retry, "
        "and no AMD capture. The signed indexes bind each derived descriptor's initial path, byte size, and SHA-256."
    ))
    task["evidence_requirements"] = requirements
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    for path in (
        FAILURE_PATH, DIAGNOSTIC_PATH, NATIVE_AUTHORITY_PATH, NATIVE_RENDERER_PATH,
        NATIVE_TEST_PATH, PRODUCER_PATH, PRODUCER_TEST_PATH, RECIPE_PATH, REGISTRY_PATH,
        KIT_LAUNCHER_PATH, KIT_LAUNCHER_TEST_PATH, RUNNER_PATH, RUNNER_TEST_PATH,
        "tools/cmd/capture-native-bootstrap-sources/expansion.go",
        "tools/internal/nativebootstrapverify/plan_replay.go",
    ):
        marker = "G:" + path
        if marker not in detail["files"]:
            detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume the exact Native V61 recipe V47, command registry V46, and destination set. Preserve "
        "all fifty-two consumed HOST_I attempts. For every derived Debian descriptor, run the exact bounded "
        "transport and record its redirect and terminal observation before content-stage reuse. Verify the "
        "signed-index byte size and SHA-256. Close a verified alias's duplicate temporary stage, count unique "
        "CAS bytes once, and retain generic redirect rejection. Keep all literal source rows, derivation rules, "
        "index bytes and digests, snapshot origin and prefix, network policy, and every other redirect unchanged. "
        "Preserve Native V60 and all earlier historical replays. Build every successor kit with the repository-owned V61 launcher renderer and verify its exact bytes before "
        "receipt issuance. The current task permits no capture. A future task needs separate authority and "
        "one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. Do not mutate "
        "historical recipes. Do not skip a derived Debian descriptor's transport because its content digest "
        "already exists. Do not follow a generic, cross-host, multi-hop, queried, or basename-changing redirect. "
        "Do not change the signed Debian index bytes, digest, snapshot origin, prefix, network, "
        "signer, or payload authority. Do not weaken path, derivation, or source validation. Do not use a fixture, proxy, "
        "credential, repository mount, ambient trust root, or retry. Do not start AMD before Intel succeeds. "
        "Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V61 launcher, uses the V61 "
        "Intel root accepted by the active runner, and binds a fresh receipt. Every derived Debian descriptor "
        "must produce its own verified transport observation before content deduplication. Every terminal body "
        "must match the signed size and SHA-256. Every other redirect must remain fail closed. Native V60 remains historical. "
        "The V169 failure remains sealed and every negative remains fail closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V169 "
        "derived Debian transport-alias failure consumed its receipt; the current task allowance is exhausted; "
        "any future Product V170 Intel capture requires separate authority and one fresh independently "
        "verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V61 renderer "
        "and select only the exact active V61 site output root; the receipt must bind recipe V47, "
        "registry V46, and the V61 destination set"
    )
    if "derived-debian-transport-alias-unbound" not in capability["invalidation"]:
        capability["invalidation"].append("derived-debian-transport-alias-unbound")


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
        "generation": "product-orchestration-v170",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_DERIVED_DEBIAN_TRANSPORT_ALIAS_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V169_CONTENT_DIGEST_ALIAS_WAS_INCORRECTLY_REJECTED_AS_NONUNIQUE_TRANSPORT",
        "observed_failure_codes": ["RUST_SOURCE_IDENTITY_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": CAPTURE_ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "RUST_SOURCE_IDENTITY_MISMATCH",
        "latest_failed_attempt_analysis": "PER_DESCRIPTOR_SIGNED_TRANSPORT_PROOF_REQUIRED_BEFORE_CONTENT_STAGE_DEDUPLICATION",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "PLAN_EXPANSION_REJECTED_BEFORE_DERIVED_TRANSPORT_OBSERVATION",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "EXACT_ALIAS_SOURCE_IDENTITY_NOT_PRESERVED_BY_GENERIC_FAILURE_DIAGNOSTIC",
        "latest_failed_attempt_source_archive_state": "NO_DERIVED_PAYLOAD_RECORDED",
        "latest_failed_attempt_derivation_state": "DUPLICATE_SIGNED_CONTENT_DIGEST_REJECTED_BEFORE_TRANSPORT_PROOF",
        "failed_attempt_receipt_state": "ALL_FIFTY_TWO_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:materializeDerivedSources"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V169_SOURCE_COMMIT,
        "predecessor_authority_sha256": V169_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "VERIFY_EACH_DERIVED_DEBIAN_TRANSPORT_BEFORE_CONTENT_STAGE_DEDUPLICATION",
        "producer_change": "ADVANCE_NATIVE_V60_TO_V61_DERIVED_DEBIAN_TRANSPORT_ALIAS_SUCCESSOR",
        "recipe_change": "PRESERVE_ALL_V60_ROWS_AND_RULES_RECIPE_V46_TO_V47_REGISTRY_V45_TO_V46",
        "producer_acceptance_change": "ALLOW_ONLY_POST_TRANSPORT_VERIFICATION_CONTENT_STAGE_REUSE",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V61_ACTIVE_WITH_V60_AND_EARLIER_HISTORICAL_REPLAY_AND_UNCHANGED_PER_ROW_DERIVATION_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "exact_v169_derived_debian_transport_alias_failure_preserved",
            "receipt_consumed_after_single_attempt",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "unknown_exact_alias_source_identity_preserved",
            "each_signed_debian_descriptor_path_size_and_sha256_authority_preserved",
            "exact_snapshot_file_sha1_basename_policy",
            "per_descriptor_transport_before_content_deduplication",
            "per_descriptor_redirect_row_recording",
            "per_descriptor_transport_observation_recording",
            "terminal_signed_size_and_sha256_revalidation",
            "verified_alias_duplicate_temporary_stage_closed",
            "unique_content_cas_and_aggregate_accounting",
            "source_disjoint_per_row_canonical_replay_unchanged",
            "generic_redirect_following_forbidden",
            "no_source_url_recorded",
            "no_query_value_recorded",
            "no_payload_byte_recorded",
            "all_literal_v60_acquisition_and_acceptance_unchanged",
            "all_v60_derivation_rules_unchanged",
            "historical_v60_and_earlier_replay",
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
    generation = _replace(copy.deepcopy(load_v169_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V170 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.roadmap.invalidation-dag.v171",
        "generation": "product-orchestration-v170",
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
        "predecessor_authority_sha256": V169_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V170_CACHE, _V170_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V170_CACHE is None or _V170_CACHE_ROOT != root:
        _V170_CACHE, _V170_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V170_CACHE)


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
        raise ValidationFailure("V170 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V170 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V170 {key} digest closure drift")
    predecessor = load_v169_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V170 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v169_snapshot(root)
    if generation.get("generation") != "product-orchestration-v170":
        raise ValidationFailure("V170 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V170 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V170 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v170"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V170 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V170 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V170 derived Debian transport alias repair\n\n"
        "V170 preserves immutable V169 and all fifty-two consumed HOST_I attempts. The V169 capture failed "
        "closed during plan expansion because Native V60 treated an existing signed content digest as proof "
        "that the derived descriptor's transport was not unique. Its empty response set and CAS are sealed. "
        "V170 advances Native V60 to V61, recipe V46 to V47, registry V45 to V46, and the output roots. For "
        "each derived Debian descriptor, capture now runs and records the exact bounded transport before it "
        "deduplicates the verified content stage. The terminal body must match the signed-index byte size and "
        "SHA-256. A verified alias closes its duplicate temporary stage. Unique CAS bytes count once. The "
        "source-disjoint verifier continues to replay and compare each canonical derived row. All literal rows, "
        "derivation rules, signed index bytes and digests, snapshot origin and prefix, network, signer, payload, "
        "and redirect authority stay unchanged. Native V60 stays historical. A future capture needs separate "
        "Product V170 authority and one fresh independently verified receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v170",
        "generation": "product-orchestration-v170",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v166",
        "generation": "product-orchestration-v170",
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
        "schema": "tetra.v1.roadmap.generation-closure.v165",
        "generation": "product-orchestration-v170",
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
        b"tetra-product-orchestration-v170\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v170",
        "manifest_version": 170,
        "generation": "product-orchestration-v170",
        "active": True,
        "predecessor": {"path": V169_POINTER, "sha256": V169_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V170 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V170 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V170 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V170 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V170 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v170-stage-", dir=root))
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
            raise ValidationFailure("published V170 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v170: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
