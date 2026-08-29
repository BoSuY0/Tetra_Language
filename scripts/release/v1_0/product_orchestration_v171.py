#!/usr/bin/env python3
"""Render Product V171 with the Native V62 transport-number repair."""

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
    """The V171 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V170_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v170.py"
V170_POINTER = "docs/contracts/release/v1-authority-manifest.v170.json"
V170_POINTER_SHA256 = "363cadb675699f1414724e66dd1fc35bea29b680d4bc9274487cd102f92a4f68"
V170_SOURCE_COMMIT = "2aacbae07eaf7f7387e0e9158f36acbb26b2dcc8"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_transport_observation_number_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v62.md"
NATIVE_AUTHORITY_SHA256 = "d4a5fbdf63ec9b0fe57e0cfb6e47095adc9ea1b048920ec96af4205c71aa181d"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v61/failed-attempts/"
    "HOST_I-V170-46592be7-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v61/diagnostics/"
    "transport-observation-number-successor-v171.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v62.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v62_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v62_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v62_transport_observation_number_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v62/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v62/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v48.json"
RECIPE_SHA256 = "d1e6077ed5f360d49da35ebf315d5bf570b03da591c4654f71763f24174978d4"
RECIPE_ID = "a524d4e9fd83bdaac06afbb020f3fd0c286e5ecee67e4f09eddaaa278c75597f"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v47.json"
REGISTRY_SHA256 = "0359211bf9e9a9f25b7d260046612a0e731f9bbbddb8f0a6997a64bfaf59bafd"
REGISTRY_ID = "028b65f126cff88f16091566d2afd2c412e17f8b2206064de5eead9d740757eb"
DESTINATION_SET_SHA256 = "7c216c0496852d08141eb0f28fcaf23623fcac5bd05ee136a554c018a05062d5"
ATTEMPT_ID = "HOST_I-V170-ATTEMPT-46592be7-d53b-4556-bc79-622f86d89afe"
CAPTURE_ATTEMPT_ID = "fc90b3f4a69341f97bfeb78820ef339a2f6f542649b0dc58f516477f040f8e6b"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v171"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v171"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V170 = _load_module(V170_MODULE_PATH, "tetra_product_orchestration_v170_for_v171")
_BASE = _V170._BASE
_PHASE_PROJECTION = _V170._PHASE_PROJECTION
_DESCENDANTS = _V170._DESCENDANTS
V170_OUTPUT_ORDER = _V170.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V170.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v171.json",
    "docs/contracts/release/v1-roadmap-task-io.v171.json",
    "docs/contracts/release/v1-external-capabilities.v167.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v167.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v171.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v171.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v172.json",
    "docs/contracts/release/v1-roadmap-coverage.v171.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v167.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v171.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v167.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v166.json",
    "docs/plans/2026-08-29-tetra-v1-product-orchestration-v171-"
    "native-source-capture-transport-observation-number-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v171.json",
    "docs/contracts/release/v1-authority-manifest.v171.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V171_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v171_native_source_capture_transport_observation_"
    "number_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V170.SOURCE_PATHS,
    V170_POINTER,
    "scripts/release/v1_0/product_orchestration_v171.py",
    "scripts/release/v1_0/validate-v1-roadmap-v171.py",
    V171_TEST_PATH,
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
    "docs/contracts/release/native-bootstrap-recipe.v48.schema.json",
    "docs/contracts/release/native-command-source-registry.v47.schema.json",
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
_PATH_REPLACEMENTS = dict(zip(V170_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V170_RECEIPT_CONSUMED", "V171_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V61_FAILURE_RECEIPT_ONLY", "V62_NEW_WRITE_ONLY"),
    (TASK_ID, "transport_observation_numbers", "GO_INT_REINDEX", "CANONICAL_JSON_NUMBER_REINDEX"),
    (TASK_ID, "latest_capture_failure_class", "SOURCE_ATTESTATION_INVALID", "TRANSPORT_OBSERVATION_NUMBER_SUCCESSOR"),
    (TASK_ID, "network_state", "TRANSPORT_AND_AUTHENTICATION_COMPLETED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "recipe_registry_destination", "V61_RECIPE_V47_REGISTRY_V46", "V62_RECIPE_V48_REGISTRY_V47"),
    (TASK_ID, "source_and_network_authority", "SIGNED_DEBIAN_INDEX_PATH_SIZE_SHA256", "UNCHANGED"),
)))
JOURNAL = ".product-orchestration-v171-transaction.json"
_V170_CACHE: dict[str, Any] | None = None
_V170_CACHE_ROOT: Path | None = None
_V171_CACHE: dict[str, Any] | None = None
_V171_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V170._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v171-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V171 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V171 source path is invalid: {path}")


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
        ("product-orchestration-v170", "product-orchestration-v171"),
        ("tetra.v1.roadmap.task-graph.v170", "tetra.v1.roadmap.task-graph.v171"),
        ("tetra.v1.roadmap.task-io.v170", "tetra.v1.roadmap.task-io.v171"),
        ("tetra.v1.external-capabilities.v166", "tetra.v1.external-capabilities.v167"),
        ("tetra.v1.roadmap.evidence-contracts.v166", "tetra.v1.roadmap.evidence-contracts.v167"),
        ("tetra.v1.roadmap.proof-registry.v170", "tetra.v1.roadmap.proof-registry.v171"),
        ("tetra.v1.roadmap.proof-case-manifest.v170", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v170", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v171", "tetra.v1.roadmap.invalidation-dag.v172"),
        ("tetra.v1.roadmap.coverage.v170", "tetra.v1.roadmap.coverage.v171"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v166", "tetra.v1.roadmap.local-output-contract-catalog.v167"),
        ("tetra.v1.roadmap-authority-registry.v170", "tetra.v1.roadmap-authority-registry.v171"),
        ("tetra.v1.roadmap.output-content-registry.v166", "tetra.v1.roadmap.output-content-registry.v167"),
        ("tetra.v1.roadmap.generation-closure.v165", "tetra.v1.roadmap.generation-closure.v166"),
        ("tetra.v1.authority-manifest.v170", "tetra.v1.authority-manifest.v171"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v170_snapshot(root: Path) -> None:
    global _V170_CACHE, _V170_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V170_POINTER) != V170_POINTER_SHA256:
        raise ValidationFailure("immutable Product V170 predecessor drift")
    if _V170_CACHE is None or _V170_CACHE_ROOT != root:
        manifest = json.loads((root / V170_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v170"
            or manifest.get("manifest_version") != 170
            or manifest.get("content_row_count") != len(V170_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V170 manifest shape drift")
        expected_paths = list(V170_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V170 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V170 content drift: {row['path']}")
        generation = _V170.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V170 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V170 proof closure drift")
        _V170_CACHE, _V170_CACHE_ROOT = generation, root


def load_v170_generation(root: Path) -> dict[str, Any]:
    validate_v170_snapshot(root)
    if _V170_CACHE is None:
        raise ValidationFailure("validated Product V170 predecessor is absent")
    return copy.deepcopy(_V170_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-transport-observation-number-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-TRANSPORT-OBSERVATION-NUMBER-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V170_POINTER}",
        f"predecessor_sha256={V170_POINTER_SHA256}",
        f"predecessor_source_commit={V170_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        f"latest_failed_capture_attempt={CAPTURE_ATTEMPT_ID}",
        "latest_failed_attempt_class=SOURCE_ATTESTATION_INVALID",
        "latest_failed_attempt_message=TRANSPORT_OBSERVATION_MISMATCH",
        "latest_failed_attempt_analysis=TRANSPORT_REINDEX_WROTE_GO_INT_WHILE_VALIDATOR_REQUIRES_JSON_NUMBER",
        "latest_failed_attempt_network=TRANSPORT_AND_AUTHENTICATION_COMPLETED_BEFORE_FINAL_ARTIFACT_VALIDATION",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_output=EMPTY_RESPONSE_SET_AND_CAS",
        "first_offending_transport_identity=UNKNOWN_FROM_SEALED_FAILURE",
        "transport_reindex_sites=LITERAL_AUTHENTICATION_SMART_HTTP_AND_DERIVED",
        "transport_ordinal=CANONICAL_JSON_NUMBER_UNSIGNED_DECIMAL",
        "transport_attempt=CANONICAL_JSON_NUMBER_UNSIGNED_DECIMAL",
        "transport_row_identity=RECOMPUTED_AFTER_CANONICAL_REINDEX",
        f"latest_failed_attempt_evidence={FAILURE_PATH}",
        f"latest_failed_attempt_evidence_sha256={_digest(ROOT / FAILURE_PATH)}",
        f"repair_diagnostic={DIAGNOSTIC_PATH}",
        f"repair_diagnostic_sha256={_digest(ROOT / DIAGNOSTIC_PATH)}",
        "repair_diagnostic_evidence_class=SEALED_V170_FAILURE_PLUS_V61_REINDEX_CONTROL_FLOW_AND_FINAL_VALIDATOR",
        f"native_authority={NATIVE_AUTHORITY_PATH}",
        f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        f"capture_producer={PRODUCER_PATH}",
        f"capture_producer_sha256={_digest(ROOT / PRODUCER_PATH)}",
        "transport_observation_change=ONE_HELPER_WRITES_JSON_NUMBER_ORDINAL_AND_ATTEMPT_THEN_RECOMPUTES_ROW_ID",
        "transport_requests=UNCHANGED",
        "transport_replay=UNCHANGED_SOURCE_DISJOINT_PER_ROW_CANONICAL_COMPARE",
        "network_authority_change=NONE",
        "payload_authority_change=NONE",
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
        "native_authority_change=V62_CANONICAL_TRANSPORT_OBSERVATION_NUMBERS",
        "recipe_registry_destination_change=V61_V47_V46_TO_V62_V48_V47",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V171_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture transport-observation number successor\n\n"
        "Product V171 preserves immutable Product V170 and all fifty-three consumed HOST_I attempts. "
        "The V170 capture completed source transport and authentication, then failed closed during final artifact "
        "construction because the producer reindexed transport rows with Go int values while the validator accepts "
        "only canonical json.Number values. The response set and CAS manifest stayed empty. The V170 capability "
        "receipt is permanently consumed. No retry is permitted.\n\n"
        "Native V62 routes all transport-row reindexing through one helper. The helper writes sequential ordinal and "
        "attempt fields as canonical JSON unsigned decimals, recomputes row identity, and then appends the row. "
        "Transport requests, redirects, authentication, source bytes and digests, derivation, content deduplication, "
        "CAS accounting, network policy, and source-disjoint replay stay unchanged. Native V61 remains immutable and "
        "historical. Recipe V48 and registry V47 preserve every other Native V61 tuple. "
        "Every mismatch remains fail closed. A future Intel attempt needs separate Product V171 authority and one fresh independently verified "
        "non-fixture receipt. AMD still waits for Intel success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_TRANSPORT_OBSERVATION_NUMBER_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_TRANSPORT_OBSERVATION_NUMBER_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_TRANSPORT_OBSERVATION_NUMBER_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_TRANSPORT_OBSERVATION_NUMBER_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V171 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V171 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or failure.get("authority_generation") != "product-orchestration-v170"
        or failure.get("source_commit") != V170_SOURCE_COMMIT
        or failure.get("authority_manifest_sha256") != V170_POINTER_SHA256
        or failure.get("failure_class") != "SOURCE_ATTESTATION_INVALID"
        or failure.get("analyzed_failure_kind") != "TRANSPORT_OBSERVATION_ROW_NUMERIC_TYPE_MISMATCH"
        or failure.get("failure_message") != "SOURCE_ATTESTATION_INVALID: TRANSPORT_OBSERVATION_MISMATCH"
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
        raise ValidationFailure("V170 transport-observation failed-attempt evidence drift")
    root_cause = diagnostic.get("root_cause", {})
    successor = diagnostic.get("selected_successor", {})
    observed = diagnostic.get("observed_failure", {})
    if (
        diagnostic.get("schema")
        != "tetra.v1.native-source-capture-transport-observation-number-successor-diagnosis.v1"
        or observed.get("capture_attempt_id") != CAPTURE_ATTEMPT_ID
        or observed.get("failure_evidence_sha256") != _digest(root / FAILURE_PATH)
        or observed.get("receipt_consumed") is not True
        or observed.get("response_set_bytes") != 0
        or observed.get("cas_regular_file_count") != 0
        or root_cause.get("all_reindex_sites_affected") is not True
        or root_cause.get("final_validator_numeric_type") != "ENCODING_JSON_NUMBER_ONLY"
        or root_cause.get("literal_and_authentication_transport_reindex_assignment") != "GO_INT_FROM_LEN_OBSERVATIONS"
        or root_cause.get("derived_transport_reindex_assignment") != "GO_INT_FROM_LEN_OBSERVATIONS"
        or root_cause.get("row_identity_recomputed_after_wrong_numeric_type") is not True
        or root_cause.get("first_offending_transport_identity_recoverable_from_sealed_failure") is not False
        or successor.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V62"
        or successor.get("central_reindex_helper") is not True
        or successor.get("ordinal_field") != "JSON_NUMBER_CANONICAL_UNSIGNED_DECIMAL"
        or successor.get("attempt_field") != "JSON_NUMBER_CANONICAL_UNSIGNED_DECIMAL"
        or successor.get("row_identity_recomputed_after_canonical_reindex") is not True
        or successor.get("receipt_reuse_permitted") is not False
        or successor.get("literal_source_rows_changed") is not False
        or successor.get("source_bytes_or_digests_changed") is not False
        or successor.get("network_policy_changed") is not False
        or successor.get("new_capture_required") is not True
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V171 transport-observation number diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v62_for_v171")
    rendered = launcher.render_run_site().decode()
    rendered_package = launcher.render_package_evidence().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or INTEL_OUTPUT not in rendered_package or AMD_OUTPUT not in rendered_package
        or "tetra-v171-$site-evidence.tar.gz" not in rendered_package
        or "native-toolchain-v61/source-intel" in rendered
        or "native-toolchain-v61/source-amd" in rendered
        or "native-toolchain-v61/" in rendered_package
    ):
        raise ValidationFailure("V171 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    expansion = (root / "tools/cmd/capture-native-bootstrap-sources/expansion.go").read_text()
    renderer = (root / NATIVE_RENDERER_PATH).read_text()
    verifier = (root / "tools/internal/nativebootstrapverify/verify.go").read_text()
    replay = (root / "tools/internal/nativebootstrapverify/plan_replay.go").read_text()
    if (
        'decisionID              = "TD-010F-A8-PRODUCT-CAPSULE-V62"' not in producer
        or "contract.ValidateExecutableRecipeV48" not in producer
        or "contract.ValidateExecutableRecipeV47" not in producer
        or producer.count("appendTransportObservations") != 3
        or expansion.count("appendTransportObservations") != 1
        or "json.Number(strconv.Itoa(len(observations)))" not in producer
        or 'row["ordinal"] = len(observations)' in producer
        or 'row["ordinal"], row["attempt"] = len(observations)' in expansion
    ):
        raise ValidationFailure("V171 transport-observation producer drift")
    if (
        'DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V62"' not in renderer
        or 'PREDECESSOR_DECISION = "TD-010F-A8-PRODUCT-CAPSULE-V61"' not in renderer
        or "native-bootstrap-recipe.v48" not in renderer
        or "native-command-source-registry.v47" not in renderer
    ):
        raise ValidationFailure("V171 Native V62 renderer drift")
    if (
        '"TD-010F-A8-PRODUCT-CAPSULE-V62"' not in verifier
        or '"TD-010F-A8-PRODUCT-CAPSULE-V61"' not in verifier
        or "contract.ValidateExecutableRecipeV48" not in verifier
        or "replayDerivedDebianSnapshotRedirect" not in replay
    ):
        raise ValidationFailure("V171 Native V62 pair verifier drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V171 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V171 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V171 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v171"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V62",
        "integration_state": "ACTIVE_V62_CANONICAL_TRANSPORT_OBSERVATION_NUMBER_AUTHORITY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v171",
        "task_io": "tetra.v1.roadmap.task-io.v171",
        "capabilities": "tetra.v1.external-capabilities.v167",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v167",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v171",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v171",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v167",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v171"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All fifty-three preserved HOST_I failures include the consumed V170 transport-observation number "
        "failure; every receipt is permanently consumed and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V170 Intel receipt is consumed. A future Product V171 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V62 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V170 failure preserves SOURCE_ATTESTATION_INVALID and the exact transport-observation diagnostic, "
        "direct exit status and timestamps, the empty response set and CAS, receipt consumption, no retry, "
        "and no AMD capture. The final validator accepts only canonical JSON numbers for transport ordinals."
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
        "Consume the exact Native V62 recipe V48, command registry V47, and destination set. Preserve "
        "all fifty-three consumed HOST_I attempts. Route every literal, authentication, smart-HTTP, and derived "
        "transport observation through one reindex helper. Write ordinal and attempt as canonical JSON numbers, "
        "then recompute row identity before append. Keep transport requests, redirects, source rows, derivation "
        "rules, source bytes and digests, authentication, content deduplication, CAS accounting, network policy, "
        "and source-disjoint replay unchanged. Preserve Native V61 and all earlier historical replays. Build every successor kit with the repository-owned V62 launcher renderer and verify its exact bytes before "
        "receipt issuance. The current task permits no capture. A future task needs separate authority and "
        "one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. Do not mutate "
        "historical recipes. Do not write Go int values into transport observation ordinal or attempt fields. "
        "Do not bypass final transport-row validation or weaken row identity. Do not change redirects, source bytes, digests, network, "
        "signer, or payload authority. Do not weaken path, derivation, or source validation. Do not use a fixture, proxy, "
        "credential, repository mount, ambient trust root, or retry. Do not start AMD before Intel succeeds. "
        "Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V62 launcher, uses the V62 "
        "Intel root accepted by the active runner, and binds a fresh receipt. Every transport observation must "
        "contain sequential canonical JSON-number ordinal and attempt fields with a matching row identity. "
        "All transport, authentication, source, and redirect checks remain fail closed. Native V61 remains historical. "
        "The V170 failure remains sealed and every negative remains fail closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V170 "
        "transport-observation number failure consumed its receipt; the current task allowance is exhausted; "
        "any future Product V171 Intel capture requires separate authority and one fresh independently "
        "verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V62 renderer "
        "and select only the exact active V62 site output root; the receipt must bind recipe V48, "
        "registry V47, and the V62 destination set"
    )
    if "transport-observation-number-noncanonical" not in capability["invalidation"]:
        capability["invalidation"].append("transport-observation-number-noncanonical")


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
        "generation": "product-orchestration-v171",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_TRANSPORT_OBSERVATION_NUMBER_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V170_TRANSPORT_ROWS_USED_GO_INT_WHILE_FINAL_VALIDATOR_REQUIRES_JSON_NUMBER",
        "observed_failure_codes": ["SOURCE_ATTESTATION_INVALID"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": CAPTURE_ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "SOURCE_ATTESTATION_INVALID",
        "latest_failed_attempt_analysis": "ALL_TRANSPORT_REINDEX_SITES_REQUIRE_CANONICAL_JSON_NUMBER_FIELDS",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "COMPLETED_BUT_FINAL_OBSERVATION_VALIDATION_REJECTED_RUNTIME_NUMERIC_TYPE",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "SOURCE_TRANSPORT_AND_AUTHENTICATION_COMPLETED",
        "latest_failed_attempt_source_archive_state": "SUCCESS_ARTIFACTS_NOT_PUBLISHED",
        "latest_failed_attempt_derivation_state": "COMPLETED_BEFORE_FINAL_TRANSPORT_ROW_VALIDATION",
        "failed_attempt_receipt_state": "ALL_FIFTY_THREE_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:appendTransportObservations"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V170_SOURCE_COMMIT,
        "predecessor_authority_sha256": V170_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "CANONICAL_JSON_NUMBER_TRANSPORT_REINDEX_BEFORE_ROW_IDENTITY",
        "producer_change": "ADVANCE_NATIVE_V61_TO_V62_TRANSPORT_OBSERVATION_NUMBER_SUCCESSOR",
        "recipe_change": "PRESERVE_ALL_V61_ROWS_AND_RULES_RECIPE_V47_TO_V48_REGISTRY_V46_TO_V47",
        "producer_acceptance_change": "ALL_TRANSPORT_REINDEX_SITES_USE_ONE_CANONICAL_NUMBER_HELPER",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V62_ACTIVE_WITH_V61_AND_EARLIER_HISTORICAL_REPLAY_AND_UNCHANGED_PER_ROW_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "exact_v170_transport_observation_number_failure_preserved",
            "receipt_consumed_after_single_attempt",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "unknown_first_offending_transport_identity_preserved",
            "all_transport_reindex_sites_covered",
            "canonical_json_number_ordinal",
            "canonical_json_number_attempt",
            "sequential_transport_numbers",
            "row_identity_recomputed_after_reindex",
            "transport_and_authentication_policy_unchanged",
            "source_disjoint_per_row_replay_unchanged",
            "no_source_url_recorded",
            "no_query_value_recorded",
            "no_payload_byte_recorded",
            "all_literal_v61_acquisition_and_acceptance_unchanged",
            "all_v61_derivation_rules_unchanged",
            "historical_v61_and_earlier_replay",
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
    generation = _replace(copy.deepcopy(load_v170_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V171 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.roadmap.invalidation-dag.v172",
        "generation": "product-orchestration-v171",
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
        "predecessor_authority_sha256": V170_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V171_CACHE, _V171_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V171_CACHE is None or _V171_CACHE_ROOT != root:
        _V171_CACHE, _V171_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V171_CACHE)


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
        raise ValidationFailure("V171 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V171 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V171 {key} digest closure drift")
    predecessor = load_v170_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V171 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v170_snapshot(root)
    if generation.get("generation") != "product-orchestration-v171":
        raise ValidationFailure("V171 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V171 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V171 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v171"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V171 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V171 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V171 transport-observation number repair\n\n"
        "V171 preserves immutable V170 and all fifty-three consumed HOST_I attempts. The V170 capture completed "
        "transport and authentication, then failed final artifact validation because transport reindexing wrote "
        "Go int values where canonical JSON numbers are required. Its empty response set and CAS manifest are sealed. "
        "V171 advances Native V61 to V62, recipe V47 to V48, registry V46 to V47, and the output roots. One helper "
        "now writes sequential canonical JSON-number ordinal and attempt fields and recomputes row identity before "
        "append. Transport requests, redirects, source bytes and digests, authentication, derivation, content "
        "deduplication, CAS accounting, network policy, and source-disjoint replay stay unchanged. Native V61 stays historical. A future capture needs separate "
        "Product V171 authority and one fresh independently verified receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v171",
        "generation": "product-orchestration-v171",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v167",
        "generation": "product-orchestration-v171",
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
        "schema": "tetra.v1.roadmap.generation-closure.v166",
        "generation": "product-orchestration-v171",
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
        b"tetra-product-orchestration-v171\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v171",
        "manifest_version": 171,
        "generation": "product-orchestration-v171",
        "active": True,
        "predecessor": {"path": V170_POINTER, "sha256": V170_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V171 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V171 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V171 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V171 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V171 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v171-stage-", dir=root))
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
            raise ValidationFailure("published V171 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v171: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
