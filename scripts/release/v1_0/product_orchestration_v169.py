#!/usr/bin/env python3
"""Render Product V169 with the Native V60 derived Debian redirect repair."""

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
    """The V169 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V168_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v168.py"
V168_POINTER = "docs/contracts/release/v1-authority-manifest.v168.json"
V168_POINTER_SHA256 = "327a587986f15692052fad40959ea6a5b16c1057c67932f193f126254400dd4a"
V168_SOURCE_COMMIT = "89ed398e18f6250f22807650151462584cdd16b9"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_derived_debian_snapshot_redirect_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v60.md"
NATIVE_AUTHORITY_SHA256 = "9fb45cd4141d03a295dd962f60965fe7fe4818e811918fbf36bb4a520651d82f"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v59/failed-attempts/"
    "HOST_I-V168-eb5902a3-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v59/diagnostics/"
    "derived-debian-snapshot-redirect-successor-v169.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v60.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v60_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v60_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v60_derived_debian_snapshot_redirect_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v60/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v60/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v46.json"
RECIPE_SHA256 = "a706ec39af6a62ba7ef094d974340c80dedd62d983c6e4cc8fa64e405f3bced5"
RECIPE_ID = "24c179c435447d2ab595852e47248639be226bcf9dd7f4f330ff17746ef8c1e8"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v45.json"
REGISTRY_SHA256 = "130130266936a85f4f83042b7d514aea0ec414eb9ddd0110645d2e22c7c2cc98"
REGISTRY_ID = "61f31b943383ebd5ac2aadaf221a3f17f90684d758a640a36d54ee9803bbf084"
DESTINATION_SET_SHA256 = "03b5cf1849bab0b8d8d6c8c78c34d24e7c51753e3b352766a966bf15b4f3e7b4"
ATTEMPT_ID = "HOST_I-V168-ATTEMPT-eb5902a3-f539-4370-9690-e9c4b21e5b66"
CAPTURE_ATTEMPT_ID = "ef21332847ba3511f5e5d09bd47b0d799e7ec1deaf517aebb253f922782b3ae7"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v169"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v169"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V168 = _load_module(V168_MODULE_PATH, "tetra_product_orchestration_v168_for_v169")
_BASE = _V168._BASE
_PHASE_PROJECTION = _V168._PHASE_PROJECTION
_DESCENDANTS = _V168._DESCENDANTS
V168_OUTPUT_ORDER = _V168.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V168.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v169.json",
    "docs/contracts/release/v1-roadmap-task-io.v169.json",
    "docs/contracts/release/v1-external-capabilities.v165.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v165.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v169.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v169.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v170.json",
    "docs/contracts/release/v1-roadmap-coverage.v169.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v165.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v169.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v165.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v164.json",
    "docs/plans/2026-08-29-tetra-v1-product-orchestration-v169-"
    "native-source-capture-derived-debian-snapshot-redirect-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v169.json",
    "docs/contracts/release/v1-authority-manifest.v169.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V169_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v169_native_source_capture_derived_debian_snapshot_"
    "redirect_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V168.SOURCE_PATHS,
    V168_POINTER,
    "scripts/release/v1_0/product_orchestration_v169.py",
    "scripts/release/v1_0/validate-v1-roadmap-v169.py",
    V169_TEST_PATH,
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
    "docs/contracts/release/native-bootstrap-recipe.v46.schema.json",
    "docs/contracts/release/native-command-source-registry.v45.schema.json",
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
_PATH_REPLACEMENTS = dict(zip(V168_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V168_RECEIPT_CONSUMED", "V169_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V59_FAILURE_RECEIPT_ONLY", "V60_NEW_WRITE_ONLY"),
    (TASK_ID, "derived_debian_redirect", "UNLISTED_SNAPSHOT_302", "EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1"),
    (TASK_ID, "latest_capture_failure_class", "SOURCE_SIGNATURE_INVALID_UNLISTED_REDIRECT", "BOUNDED_SNAPSHOT_REDIRECT_SUCCESSOR"),
    (TASK_ID, "network_state", "SIGNED_DEBIAN_CLOSURE_DERIVED_FIRST_PACKAGE_REDIRECT_REJECTED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "recipe_registry_destination", "V59_RECIPE_V45_REGISTRY_V44", "V60_RECIPE_V46_REGISTRY_V45"),
    (TASK_ID, "source_and_network_authority", "SIGNED_DEBIAN_INDEX_PATH_SIZE_SHA256", "UNCHANGED"),
)))
JOURNAL = ".product-orchestration-v169-transaction.json"
_V168_CACHE: dict[str, Any] | None = None
_V168_CACHE_ROOT: Path | None = None
_V169_CACHE: dict[str, Any] | None = None
_V169_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V168._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v169-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V169 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V169 source path is invalid: {path}")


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
        ("product-orchestration-v168", "product-orchestration-v169"),
        ("tetra.v1.roadmap.task-graph.v168", "tetra.v1.roadmap.task-graph.v169"),
        ("tetra.v1.roadmap.task-io.v168", "tetra.v1.roadmap.task-io.v169"),
        ("tetra.v1.external-capabilities.v164", "tetra.v1.external-capabilities.v165"),
        ("tetra.v1.roadmap.evidence-contracts.v164", "tetra.v1.roadmap.evidence-contracts.v165"),
        ("tetra.v1.roadmap.proof-registry.v168", "tetra.v1.roadmap.proof-registry.v169"),
        ("tetra.v1.roadmap.proof-case-manifest.v168", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v168", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v169", "tetra.v1.roadmap.invalidation-dag.v170"),
        ("tetra.v1.roadmap.coverage.v168", "tetra.v1.roadmap.coverage.v169"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v164", "tetra.v1.roadmap.local-output-contract-catalog.v165"),
        ("tetra.v1.roadmap-authority-registry.v168", "tetra.v1.roadmap-authority-registry.v169"),
        ("tetra.v1.roadmap.output-content-registry.v164", "tetra.v1.roadmap.output-content-registry.v165"),
        ("tetra.v1.roadmap.generation-closure.v163", "tetra.v1.roadmap.generation-closure.v164"),
        ("tetra.v1.authority-manifest.v168", "tetra.v1.authority-manifest.v169"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v168_snapshot(root: Path) -> None:
    global _V168_CACHE, _V168_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V168_POINTER) != V168_POINTER_SHA256:
        raise ValidationFailure("immutable Product V168 predecessor drift")
    if _V168_CACHE is None or _V168_CACHE_ROOT != root:
        manifest = json.loads((root / V168_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v168"
            or manifest.get("manifest_version") != 168
            or manifest.get("content_row_count") != len(V168_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V168 manifest shape drift")
        expected_paths = list(V168_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V168 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V168 content drift: {row['path']}")
        generation = _V168.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V168 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V168 proof closure drift")
        _V168_CACHE, _V168_CACHE_ROOT = generation, root


def load_v168_generation(root: Path) -> dict[str, Any]:
    validate_v168_snapshot(root)
    if _V168_CACHE is None:
        raise ValidationFailure("validated Product V168 predecessor is absent")
    return copy.deepcopy(_V168_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-derived-debian-snapshot-redirect-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-DERIVED-DEBIAN-SNAPSHOT-REDIRECT-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V168_POINTER}",
        f"predecessor_sha256={V168_POINTER_SHA256}",
        f"predecessor_source_commit={V168_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        f"latest_failed_capture_attempt={CAPTURE_ATTEMPT_ID}",
        "latest_failed_attempt_class=SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis=SIGNED_DEBIAN_DERIVED_ROW_PROJECTED_ZERO_REDIRECTS_BUT_SNAPSHOT_RETURNED_SAME_HOST_302",
        "latest_failed_attempt_network=SIGNED_INDEX_CAPTURE_AND_DERIVATION_COMPLETED_FIRST_PACKAGE_REDIRECT_REJECTED",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS",
        "failed_source_id=SL-DEBIAN-BINARY-BASH-5-2-15-2-B13-AMD64-82130bb6a560cd2a",
        "failed_redirect_status=302",
        "failed_redirect_source_host=snapshot.debian.org",
        "failed_redirect_destination_host=snapshot.debian.org",
        "package_redirect_policy=EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1",
        "package_redirect_count=1",
        "package_redirect_object=LOWERCASE_HEX_WIDTH_40",
        "package_redirect_filename=SAME_DECODED_SIGNED_INDEX_BASENAME",
        "package_redirect_userinfo_query_fragment=FORBIDDEN",
        "terminal_payload=EXACT_SIGNED_INDEX_SIZE_AND_SHA256",
        f"latest_failed_attempt_evidence={FAILURE_PATH}",
        f"latest_failed_attempt_evidence_sha256={_digest(ROOT / FAILURE_PATH)}",
        f"repair_diagnostic={DIAGNOSTIC_PATH}",
        f"repair_diagnostic_sha256={_digest(ROOT / DIAGNOSTIC_PATH)}",
        "repair_diagnostic_evidence_class=SEALED_FAILURE_PLUS_SIGNED_INDEX_DERIVATION_AND_SANITIZED_REDIRECT_IDENTITY",
        f"native_authority={NATIVE_AUTHORITY_PATH}",
        f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        f"capture_producer={PRODUCER_PATH}",
        f"capture_producer_sha256={_digest(ROOT / PRODUCER_PATH)}",
        "derived_debian_redirect_authority_change=ADD_EXACT_STRUCTURAL_POLICY_TO_ACTIVE_DEBIAN_RULE",
        "derived_debian_redirect_capture=RECORD_EXACT_ACCEPTED_ROW_AND_TERMINAL_PATH",
        "derived_debian_redirect_replay=SOURCE_DISJOINT_STRUCTURAL_VALIDATION_AND_CANONICAL_ROW_COMPARE",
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
        "native_authority_change=V60_BOUNDED_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_RULE_ONLY",
        "recipe_registry_destination_change=V59_V45_V44_TO_V60_V46_V45",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V169_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture derived Debian snapshot redirect successor\n\n"
        "Product V169 preserves immutable Product V168 and all fifty-one consumed HOST_I attempts. "
        "The V168 capture authenticated the Debian indexes, derived the dependency closure, and then failed "
        "closed because the first derived package row projected zero redirects while snapshot.debian.org "
        "returned a same-host 302 to its file object path. The response set and CAS stayed empty. The V168 "
        "capability receipt is permanently consumed. No retry is permitted.\n\n"
        "Native V60 binds EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1 in the Debian derivation rule. It permits one "
        "same-host HTTPS 302 only to /file/<40-lowercase-hex>/<same-decoded-basename>, forbids user information, "
        "query, and fragment data, and still requires the signed-index byte size and SHA-256. Capture records "
        "the exact redirect row. The source-disjoint verifier validates the same profile and compares the full "
        "canonical derived row. All literal rows and all other source, network, signer, and payload policies "
        "stay unchanged. Native V59 stays immutable and historical. Recipe V46 and registry V45 preserve every "
        "other V59 tuple. Every mismatch remains fail closed. A future Intel attempt "
        "needs separate Product V169 authority and one fresh independently verified "
        "non-fixture receipt. AMD still waits for Intel success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V169 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V169 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or failure.get("authority_generation") != "product-orchestration-v168"
        or failure.get("source_commit") != V168_SOURCE_COMMIT
        or failure.get("authority_manifest_sha256") != V168_POINTER_SHA256
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("analyzed_failure_kind")
        != "SNAPSHOT_DEBIAN_UNLISTED_302_OBJECT_REDIRECT"
        or "HTTP unlisted redirect" not in failure.get("failure_message", "")
        or "status=302" not in failure.get("failure_message", "")
        or "source=https://snapshot.debian.org/archive/debian/" not in failure.get("failure_message", "")
        or "destination=https://snapshot.debian.org/file/" not in failure.get("failure_message", "")
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("capture_output_created") is not True
        or failure.get("amd_capture_started") is not False
        or failure.get("cas_regular_file_count") != 0
        or failure.get("response_set_bytes") != 0
        or failure.get("source_url_observed") is not True
        or failure.get("query_values_recorded") is not False
        or failure.get("payload_bytes_recorded") is not False
        or failure.get("network_capture_started_inferred_from_failure_path") is not True
        or failure.get("transport_connection_established_inferred_from_failure_path") is not True
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V168 derived Debian redirect failed-attempt evidence drift")
    root_cause = diagnostic.get("root_cause", {})
    successor = diagnostic.get("selected_successor", {})
    observed = diagnostic.get("observed_failure", {})
    if (
        diagnostic.get("schema")
        != "tetra.v1.native-source-capture-derived-debian-snapshot-redirect-successor-diagnosis.v1"
        or observed.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or observed.get("failure_evidence_sha256") != _digest(root / FAILURE_PATH)
        or observed.get("receipt_consumed") is not True
        or observed.get("payload_bytes_recorded") is not False
        or root_cause.get("safe_generic_redirect_following") is not False
        or root_cause.get("signed_index_authority")
        != "INITIAL_PATH_PLUS_EXACT_SIZE_PLUS_SHA256"
        or successor.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V60"
        or successor.get("package_redirect_policy")
        != "EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1"
        or successor.get("implementation")
        != "CAPTURE_AND_SOURCE_DISJOINT_REPLAY_OF_ONE_BOUNDED_DERIVED_DEBIAN_SNAPSHOT_REDIRECT"
        or successor.get("literal_source_rows_changed") is not False
        or successor.get("signed_debian_index_bytes_or_digest_changed") is not False
        or successor.get("snapshot_origin_or_prefix_changed") is not False
        or successor.get("network_policy_changed") is not False
        or successor.get("new_capture_required") is not True
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V169 derived Debian snapshot redirect diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v60_for_v169")
    rendered = launcher.render_run_site().decode()
    rendered_package = launcher.render_package_evidence().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or INTEL_OUTPUT not in rendered_package or AMD_OUTPUT not in rendered_package
        or "tetra-v169-$site-evidence.tar.gz" not in rendered_package
        or "native-toolchain-v59/source-intel" in rendered
        or "native-toolchain-v59/source-amd" in rendered
        or "native-toolchain-v59/" in rendered_package
    ):
        raise ValidationFailure("V169 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    expansion = (root / "tools/cmd/capture-native-bootstrap-sources/expansion.go").read_text()
    renderer = (root / NATIVE_RENDERER_PATH).read_text()
    verifier = (root / "tools/internal/nativebootstrapverify/verify.go").read_text()
    replay = (root / "tools/internal/nativebootstrapverify/plan_replay.go").read_text()
    if (
        'decisionID              = "TD-010F-A8-PRODUCT-CAPSULE-V60"' not in producer
        or "contract.ValidateExecutableRecipeV46" not in producer
        or "contract.ValidateExecutableRecipeV45" not in producer
        or 'required = append(required, "package_redirect_policy")' not in producer
        or "validateDerivedDebianSnapshotRedirect" not in producer
        or "downloadDerivedDebianSnapshotExpected" not in expansion
    ):
        raise ValidationFailure("V169 derived Debian redirect producer drift")
    if (
        'DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V60"' not in renderer
        or 'PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V59"' not in renderer
        or "native-bootstrap-recipe.v46" not in renderer
        or "native-command-source-registry.v45" not in renderer
        or '"package_redirect_policy=" + PACKAGE_REDIRECT_POLICY' not in renderer
    ):
        raise ValidationFailure("V169 Native V60 renderer drift")
    if (
        '"TD-010F-A8-PRODUCT-CAPSULE-V60"' not in verifier
        or '"TD-010F-A8-PRODUCT-CAPSULE-V59"' not in verifier
        or "contract.ValidateExecutableRecipeV46" not in verifier
        or "replayDerivedDebianSnapshotRedirect" not in replay
    ):
        raise ValidationFailure("V169 Native V60 pair verifier drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V169 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V169 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V169 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v169"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V60",
        "integration_state": "ACTIVE_V60_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_AUTHORITY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v169",
        "task_io": "tetra.v1.roadmap.task-io.v169",
        "capabilities": "tetra.v1.external-capabilities.v165",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v165",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v169",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v169",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v165",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v169"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All fifty-one preserved HOST_I failures include the consumed V168 derived Debian snapshot "
        "redirect failure; every receipt is permanently consumed and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V168 Intel receipt is consumed. A future Product V169 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V60 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V168 failure preserves SOURCE_SIGNATURE_INVALID, the exact sanitized same-host 302 diagnostic, "
        "direct exit status and timestamps, the empty response set and CAS, receipt consumption, no retry, "
        "and no AMD capture. The signed indexes bind each derived initial path, byte size, and SHA-256."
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
        "Consume the exact Native V60 recipe V46, command registry V45, and destination set. Preserve "
        "all fifty-one consumed HOST_I attempts. Bind EXACT_SNAPSHOT_FILE_SHA1_BASENAME_V1 in the active "
        "Debian derivation rule. Permit exactly one HTTPS same-host 302 to /file/<40-lowercase-hex>/"
        "<same-decoded-basename>, with no user information, query, or fragment. Require the signed-index "
        "byte size and SHA-256, record the exact redirect, and source-disjointly replay its bounded profile. "
        "Keep all literal source rows, index bytes and digests, snapshot origin and prefix, network policy, "
        "and every other redirect unchanged. Preserve Native V59 and all earlier historical replays. Build every "
        "successor kit with the repository-owned V60 launcher renderer and verify its exact bytes before "
        "receipt issuance. The current task permits no capture. A future task needs separate authority and "
        "one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. Do not mutate "
        "historical recipes. Do not follow a generic, cross-host, multi-hop, queried, or basename-changing "
        "redirect. Do not change the signed Debian index bytes, digest, snapshot origin, prefix, network, "
        "signer, or payload authority. Do not weaken path, derivation, or source validation. Do not use a fixture, proxy, "
        "credential, repository mount, ambient trust root, or retry. Do not start AMD before Intel succeeds. "
        "Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V60 launcher, uses the V60 "
        "Intel root accepted by the active runner, and binds a fresh receipt. Every derived Debian redirect "
        "must match the bounded profile and its terminal body must match the signed size and SHA-256. "
        "Every other redirect must remain fail closed. Native V59 remains historical. "
        "The V168 failure remains sealed and every negative remains fail closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V168 "
        "derived Debian snapshot redirect failure consumed its receipt; the current task allowance is exhausted; "
        "any future Product V169 Intel capture requires separate authority and one fresh independently "
        "verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V60 renderer "
        "and select only the exact active V60 site output root; the receipt must bind recipe V46, "
        "registry V45, and the V60 destination set"
    )
    if "derived-debian-snapshot-redirect-unbound" not in capability["invalidation"]:
        capability["invalidation"].append("derived-debian-snapshot-redirect-unbound")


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
        "generation": "product-orchestration-v169",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V168_DERIVED_DEBIAN_SNAPSHOT_302_WAS_NOT_AUTHORITY_BOUND",
        "observed_failure_codes": ["SOURCE_SIGNATURE_INVALID"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": CAPTURE_ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis": "BOUNDED_SAME_HOST_SNAPSHOT_FILE_REDIRECT_POLICY_REQUIRED_FOR_SIGNED_INDEX_DERIVED_ROWS",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "SIGNED_INDEX_CAPTURE_AND_DERIVATION_COMPLETED_FIRST_PACKAGE_REDIRECT_REJECTED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "SIGNED_DEBIAN_INDEX_PATH_SIZE_AND_SHA256_AUTHORITY_PRESERVED",
        "latest_failed_attempt_source_archive_state": "FIRST_DERIVED_PACKAGE_PAYLOAD_NOT_RECORDED",
        "latest_failed_attempt_derivation_state": "DERIVED_PACKAGE_ROW_PROJECTED_ZERO_REDIRECTS",
        "failed_attempt_receipt_state": "ALL_FIFTY_ONE_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:materializeDerivedSources"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V168_SOURCE_COMMIT,
        "predecessor_authority_sha256": V168_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "CAPTURE_ONE_BOUNDED_SNAPSHOT_FILE_REDIRECT_FOR_DERIVED_DEBIAN_ROWS",
        "producer_change": "ADVANCE_NATIVE_V59_TO_V60_DERIVED_DEBIAN_SNAPSHOT_REDIRECT_SUCCESSOR",
        "recipe_change": "ADD_EXACT_PACKAGE_REDIRECT_POLICY_RECIPE_V45_TO_V46_REGISTRY_V44_TO_V45",
        "producer_acceptance_change": "REJECT_CROSS_HOST_MULTI_HOP_QUERIED_NON_SHA1_OR_BASENAME_CHANGING_REDIRECT",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V60_ACTIVE_WITH_V59_AND_EARLIER_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "exact_v168_derived_debian_snapshot_redirect_failure_preserved",
            "receipt_consumed_after_network_capture",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "signed_debian_index_path_size_and_sha256_authority_preserved",
            "exact_snapshot_file_sha1_basename_policy",
            "one_hop_same_host_https_302_only",
            "snapshot_archive_to_file_path_profile",
            "lowercase_sha1_object_component",
            "same_decoded_signed_index_basename",
            "userinfo_query_and_fragment_rejection",
            "terminal_signed_size_and_sha256_revalidation",
            "exact_accepted_redirect_row_recording",
            "source_disjoint_structural_redirect_replay",
            "generic_redirect_following_forbidden",
            "no_source_url_recorded",
            "no_query_value_recorded",
            "no_payload_byte_recorded",
            "all_literal_v59_acquisition_and_acceptance_unchanged",
            "historical_v59_and_earlier_replay",
            "single_derived_debian_derivation_rule_successor",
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
    generation = _replace(copy.deepcopy(load_v168_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V169 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.roadmap.invalidation-dag.v170",
        "generation": "product-orchestration-v169",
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
        "predecessor_authority_sha256": V168_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V169_CACHE, _V169_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V169_CACHE is None or _V169_CACHE_ROOT != root:
        _V169_CACHE, _V169_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V169_CACHE)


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
        raise ValidationFailure("V169 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V169 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V169 {key} digest closure drift")
    predecessor = load_v168_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V169 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v168_snapshot(root)
    if generation.get("generation") != "product-orchestration-v169":
        raise ValidationFailure("V169 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V169 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V169 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v169"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V169 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V169 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V169 derived Debian snapshot redirect repair\n\n"
        "V169 preserves immutable V168 and all fifty-one consumed HOST_I attempts. The V168 capture "
        "authenticated the Debian indexes, derived the dependency closure, and then failed closed with "
        "SOURCE_SIGNATURE_INVALID because the first derived package row projected zero redirects while "
        "snapshot.debian.org returned a same-host 302 to its file object path. Its empty response set and CAS "
        "are sealed. V169 advances Native V59 to V60, recipe V45 to V46, registry V44 to V45, and the output "
        "roots. It permits exactly one HTTPS same-host 302 from the snapshot archive path to "
        "/file/<40-lowercase-hex>/<same-decoded-basename>. It rejects user information, query, fragment, "
        "cross-host, multi-hop, non-SHA1-object, and basename-changing redirects. The terminal body must still "
        "match the signed-index byte size and SHA-256. Capture records the exact accepted redirect. The "
        "source-disjoint verifier validates the structural profile and compares the canonical row. All literal "
        "rows, signed index bytes and digests, snapshot origin and prefix, network, signer, payload, and other "
        "redirect authority stay unchanged. Native V59 stays historical. A future capture needs separate "
        "Product V169 authority and one fresh independently verified receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v169",
        "generation": "product-orchestration-v169",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v165",
        "generation": "product-orchestration-v169",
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
        "schema": "tetra.v1.roadmap.generation-closure.v164",
        "generation": "product-orchestration-v169",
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
        b"tetra-product-orchestration-v169\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v169",
        "manifest_version": 169,
        "generation": "product-orchestration-v169",
        "active": True,
        "predecessor": {"path": V168_POINTER, "sha256": V168_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V169 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V169 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V169 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V169 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V169 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v169-stage-", dir=root))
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
            raise ValidationFailure("published V169 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v169: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
