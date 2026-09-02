#!/usr/bin/env python3
"""Render Product V148 with the Native V39 redirect diagnostic repair."""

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
    """The V148 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V147_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v147.py"
V147_POINTER = "docs/contracts/release/v1-authority-manifest.v147.json"
V147_POINTER_SHA256 = "bd05fbcce4fff37a18e2e956d8ed67f4097ff4f6403d8399a0f9b7ffa78af036"
V147_SOURCE_COMMIT = "1743a61595a4822d74b9d4ed09cd4399f6ee0df5"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_listed_redirect_diagnostic_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v39.md"
NATIVE_AUTHORITY_SHA256 = "9d10be4425b14fec9ec354db40b2e550ff606281f410aa2ca193ce135e67daeb"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v38/failed-attempts/"
    "HOST_I-V147-4dbda6d0-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v38/diagnostics/"
    "listed-redirect-identity-mismatch-v148.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v39.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v39_test.py"
)
NATIVE_RENDERER_PATH = "scripts/release/v1_0/native_toolchain_v39_source_capture.py"
NATIVE_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "native_toolchain_v39_listed_redirect_diagnostic_authority_successor_test.py"
)
PRODUCER_PATH = "tools/cmd/capture-native-bootstrap-sources/main.go"
PRODUCER_TEST_PATH = "tools/cmd/capture-native-bootstrap-sources/main_test.go"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v39/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v39/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v25.json"
RECIPE_SHA256 = "a6eb2592d0cb9d2f0cb801ba93399d7a62a8ae0d8947c816c784a2aec9f70127"
RECIPE_ID = "1cf3a66185a15f375455757ecbe3dc1aa9046450aafbad433491ca708cca1339"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v24.json"
REGISTRY_SHA256 = "877aea3066104fdac5bb7165cf55ae0aefb9a8419885dff0df52ad777177bf1f"
REGISTRY_ID = "f10b95027385c23092c8a194775bd57c9dc9094359da5b222d5038f59f546cc0"
DESTINATION_SET_SHA256 = "99aacbfabf782d1830dd1783c3813101197fe6f66d666fce0bf914ff5a3ca98a"
ATTEMPT_ID = "HOST_I-V147-ATTEMPT-b0d51d9e-2895-4656-a7cd-73316e26eb48"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v148"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v148"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V147 = _load_module(V147_MODULE_PATH, "tetra_product_orchestration_v147_for_v148")
_BASE = _V147._BASE
_PHASE_PROJECTION = _V147._PHASE_PROJECTION
_DESCENDANTS = _V147._DESCENDANTS
V147_OUTPUT_ORDER = _V147.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V147.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v148.json",
    "docs/contracts/release/v1-roadmap-task-io.v148.json",
    "docs/contracts/release/v1-external-capabilities.v144.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v144.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v148.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v148.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v149.json",
    "docs/contracts/release/v1-roadmap-coverage.v148.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v144.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v148.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v144.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v143.json",
    "docs/plans/2026-08-28-tetra-v1-product-orchestration-v148-"
    "native-source-capture-listed-redirect-diagnostic-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v148.json",
    "docs/contracts/release/v1-authority-manifest.v148.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V148_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v148_native_source_capture_listed_redirect_diagnostic_"
    "authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V147.SOURCE_PATHS,
    V147_POINTER,
    "scripts/release/v1_0/product_orchestration_v148.py",
    "scripts/release/v1_0/validate-v1-roadmap-v148.py",
    V148_TEST_PATH,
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
    "docs/contracts/release/native-bootstrap-recipe.v25.schema.json",
    "docs/contracts/release/native-command-source-registry.v24.schema.json",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
))))
_PATH_REPLACEMENTS = dict(zip(V147_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V147_RECEIPT_CONSUMED", "V148_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "V38_FAILURE_RECEIPT_ONLY", "V39_NEW_WRITE_ONLY"),
    (TASK_ID, "latest_capture_failure_class", "LISTED_REDIRECT_IDENTITY_MISMATCH_CONTEXT_ABSENT", "DIAGNOSTIC_CAPABLE_SUCCESSOR"),
    (TASK_ID, "network_state", "STARTED_REDIRECT_REJECTED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "producer_diagnostic", "GENERIC_LISTED_REDIRECT_MISMATCH", "SANITIZED_EXPECTED_AND_OBSERVED_CONTEXT"),
    (TASK_ID, "recipe_registry_destination", "V38_RECIPE_V24_REGISTRY_V23", "V39_RECIPE_V25_REGISTRY_V24"),
    (TASK_ID, "redirect_acceptance", "EXACT_FAIL_CLOSED", "UNCHANGED"),
)))
JOURNAL = ".product-orchestration-v148-transaction.json"
_V147_CACHE: dict[str, Any] | None = None
_V147_CACHE_ROOT: Path | None = None
_V148_CACHE: dict[str, Any] | None = None
_V148_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V147._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v148-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V148 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V148 source path is invalid: {path}")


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
        ("product-orchestration-v147", "product-orchestration-v148"),
        ("tetra.v1.roadmap.task-graph.v147", "tetra.v1.roadmap.task-graph.v148"),
        ("tetra.v1.roadmap.task-io.v147", "tetra.v1.roadmap.task-io.v148"),
        ("tetra.v1.external-capabilities.v143", "tetra.v1.external-capabilities.v144"),
        ("tetra.v1.roadmap.evidence-contracts.v143", "tetra.v1.roadmap.evidence-contracts.v144"),
        ("tetra.v1.roadmap.proof-registry.v147", "tetra.v1.roadmap.proof-registry.v148"),
        ("tetra.v1.roadmap.proof-case-manifest.v147", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v147", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v148", "tetra.v1.roadmap.invalidation-dag.v149"),
        ("tetra.v1.roadmap.coverage.v147", "tetra.v1.roadmap.coverage.v148"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v143", "tetra.v1.roadmap.local-output-contract-catalog.v144"),
        ("tetra.v1.roadmap-authority-registry.v147", "tetra.v1.roadmap-authority-registry.v148"),
        ("tetra.v1.roadmap.output-content-registry.v143", "tetra.v1.roadmap.output-content-registry.v144"),
        ("tetra.v1.roadmap.generation-closure.v142", "tetra.v1.roadmap.generation-closure.v143"),
        ("tetra.v1.authority-manifest.v147", "tetra.v1.authority-manifest.v148"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v147_snapshot(root: Path) -> None:
    global _V147_CACHE, _V147_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V147_POINTER) != V147_POINTER_SHA256:
        raise ValidationFailure("immutable Product V147 predecessor drift")
    if _V147_CACHE is None or _V147_CACHE_ROOT != root:
        manifest = json.loads((root / V147_POINTER).read_bytes())
        if (
            manifest.get("generation") != "product-orchestration-v147"
            or manifest.get("manifest_version") != 147
            or manifest.get("content_row_count") != len(V147_OUTPUT_ORDER) - 1
        ):
            raise ValidationFailure("immutable Product V147 manifest shape drift")
        expected_paths = list(V147_OUTPUT_ORDER[:-1])
        rows = manifest.get("content_rows")
        if not isinstance(rows, list) or [row.get("path") for row in rows] != expected_paths:
            raise ValidationFailure("immutable Product V147 content inventory drift")
        for row in rows:
            path = root / row["path"]
            if (
                not path.is_file()
                or row.get("bytes_u64") != str(path.stat().st_size)
                or row.get("sha256") != _digest(path)
            ):
                raise ValidationFailure(f"immutable Product V147 content drift: {row['path']}")
        generation = _V147.load_generation(root)
        if _BASE._selector_identity_issues(generation):
            raise ValidationFailure("immutable Product V147 selector closure drift")
        if _BASE._proof_ref_mismatches(generation):
            raise ValidationFailure("immutable Product V147 proof closure drift")
        _V147_CACHE, _V147_CACHE_ROOT = generation, root


def load_v147_generation(root: Path) -> dict[str, Any]:
    validate_v147_snapshot(root)
    if _V147_CACHE is None:
        raise ValidationFailure("validated Product V147 predecessor is absent")
    return copy.deepcopy(_V147_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-listed-redirect-diagnostic-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-LISTED-REDIRECT-DIAGNOSTIC-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V147_POINTER}",
        f"predecessor_sha256={V147_POINTER_SHA256}",
        f"predecessor_source_commit={V147_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        "latest_failed_attempt_class=SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis=LISTED_REDIRECT_IDENTITY_MISMATCH_CONTEXT_ABSENT",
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
        "capture_diagnostic_change=SANITIZED_LISTED_REDIRECT_EXPECTED_AND_OBSERVED_CONTEXT",
        "capture_acceptance_change=NONE_KEEP_EXACT_FAIL_CLOSED_VALIDATION",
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
        "native_authority_change=V39_LISTED_REDIRECT_DIAGNOSTIC_SUCCESSOR",
        "recipe_registry_destination_change=V38_V24_V23_TO_V39_V25_V24",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V148_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture listed redirect diagnostic authority successor\n\n"
        "Product V148 preserves immutable Product V147 and all thirty consumed "
        "HOST_I attempts. The one V147 attempt reached the network and rejected a listed "
        "redirect identity. It emitted only a generic mismatch message. The failure "
        "receipt, empty response set, and empty CAS are sealed. The capability receipt "
        "remains permanently consumed.\n\n"
        "The repair advances Native V38 to V39, recipe V24 to V25, and registry V23 to "
        "V24. It changes no acquisition row or redirect acceptance. The producer now "
        "emits sanitized expected and observed redirect context. A future Intel attempt "
        "needs separate Product V148 authority and one "
        "fresh independently verified non-fixture receipt. AMD still waits for Intel "
        "success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_LISTED_REDIRECT_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_LISTED_REDIRECT_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_LISTED_REDIRECT_DIAGNOSTIC_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_LISTED_REDIRECT_DIAGNOSTIC_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V148 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V148 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("capture_attempt_id") != "4dbda6d0ef6c10406b1a06452c22f5ca1df16893ec4bdae709f7a609b5d0f36f"
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("failure_message") != "SOURCE_SIGNATURE_INVALID: redirect identity mismatch"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("network_capture_started") is not True
        or failure.get("capture_output_created") is not True
        or failure.get("amd_capture_started") is not False
        or failure.get("cas_regular_file_count") != 0
        or failure.get("response_set_bytes") != 0
        or failure.get("source_id_observed") is not False
        or failure.get("redirect_destination_identity_observed") is not False
    ):
        raise ValidationFailure("V147 failed-attempt evidence drift")
    if (
        diagnostic.get("observed_failure", {}).get("capture_attempt_id") != failure.get("capture_attempt_id")
        or diagnostic.get("root_cause", {}).get("producer_diagnostic_gap")
        != "DOWNLOAD_EXPECTED_COLLAPSES_LISTED_REDIRECT_MISMATCH_TO_GENERIC_MESSAGE"
        or diagnostic.get("selected_successor", {}).get("decision_id")
        != "TD-010F-A8-PRODUCT-CAPSULE-V39"
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V148 listed-redirect diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v39_for_v148")
    rendered = launcher.render_run_site().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or "native-toolchain-v38/source-intel" in rendered
        or "native-toolchain-v38/source-amd" in rendered
    ):
        raise ValidationFailure("V148 authoritative kit launcher drift")
    producer = (root / PRODUCER_PATH).read_text()
    if (
        'decisionID             = "TD-010F-A8-PRODUCT-CAPSULE-V39"' not in producer
        or "contract.ValidateExecutableRecipeV25" not in producer
        or "httpListedRedirectMismatchError" not in producer
    ):
        raise ValidationFailure("V148 diagnostic-capable producer drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V148 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V148 recipe drift")
    if _digest(root / REGISTRY_PATH) != REGISTRY_SHA256:
        raise ValidationFailure("V148 registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v148"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V39",
        "integration_state": "ACTIVE_V39_LISTED_REDIRECT_DIAGNOSTIC_RECOVERY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v148",
        "task_io": "tetra.v1.roadmap.task-io.v148",
        "capabilities": "tetra.v1.external-capabilities.v144",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v144",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v148",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v148",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v144",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v148"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All thirty preserved HOST_I failures include the consumed V147 listed-redirect "
        "identity mismatch; every receipt is permanently consumed and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V147 Intel receipt is consumed. A future Product V148 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V39 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V147 failure preserves SOURCE_SIGNATURE_INVALID, the generic listed-redirect "
        "mismatch diagnostic, direct exit status and timestamps, the empty response set "
        "and CAS, and proves no retry or AMD capture."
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
        "Consume the exact Native V39 recipe V25, command registry V24 and destination "
        "set without changing acquisition or transport authority. Preserve all thirty "
        "consumed HOST_I attempts. The V147 attempt rejected a listed redirect but omitted "
        "the mismatch context. Build every successor kit with the repository-owned V39 "
        "launcher renderer and verify its exact bytes before receipt issuance. The current "
        "task permits no capture. A future task "
        "needs separate authority and one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. "
        "Do not guess or relax any redirect tuple. Do not change Native V39 acquisition, "
        "network, source, hash, or authentication authority, use a fixture, proxy, credential, "
        "repository mount, ambient trust root, retry, or start AMD before Intel succeeds. "
        "Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V39 launcher, "
        "uses the V39 Intel root accepted by the active runner, and binds a fresh receipt. "
        "If the redirect still differs, the failure binds sanitized expected and observed "
        "context. The V147 failure remains sealed and every negative remains fail-closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V147 "
        "listed-redirect mismatch consumed its receipt; the current task allowance is exhausted; "
        "any future Product V148 Intel capture requires separate authority and one fresh "
        "independently verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V39 renderer "
        "and select only the exact active V39 site output root; the receipt must bind recipe V25, "
        "registry V24, and the V39 destination set"
    )
    if "listed-redirect-mismatch-diagnostic-context-absent" not in capability["invalidation"]:
        capability["invalidation"].append("listed-redirect-mismatch-diagnostic-context-absent")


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
        "generation": "product-orchestration-v148",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_LISTED_REDIRECT_DIAGNOSTIC_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V147_LISTED_REDIRECT_IDENTITY_MISMATCH_CONTEXT_ABSENT",
        "observed_failure_codes": ["SOURCE_SIGNATURE_INVALID"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": "4dbda6d0ef6c10406b1a06452c22f5ca1df16893ec4bdae709f7a609b5d0f36f",
        "latest_failed_capture_attempt_id_state": "SEALED_FAILURE_RECEIPT",
        "latest_failed_attempt_capture_class": "SOURCE_SIGNATURE_INVALID",
        "latest_failed_attempt_analysis": "LISTED_REDIRECT_IDENTITY_MISMATCH_CONTEXT_ABSENT",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "CONNECTION_ESTABLISHED_REDIRECT_REJECTED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "NOT_OBSERVED",
        "latest_failed_attempt_source_archive_state": "NOT_DOWNLOADED",
        "failed_attempt_receipt_state": "ALL_THIRTY_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["capture-native-bootstrap-sources:downloadExpected"],
        "mismatched_output_locators": [],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V147_SOURCE_COMMIT,
        "predecessor_authority_sha256": V147_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "BIND_SANITIZED_LISTED_REDIRECT_EXPECTED_AND_OBSERVED_CONTEXT",
        "producer_change": "ADVANCE_NATIVE_V38_TO_V39_DIAGNOSTIC_CAPABLE_SUCCESSOR",
        "recipe_change": "IDENTITY_ONLY_V24_TO_V25",
        "producer_acceptance_change": "NONE_KEEP_EXACT_REDIRECT_FAIL_CLOSED",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "V39_ACTIVE_WITH_V38_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "listed_redirect_identity_mismatch_context_absent",
            "receipt_consumed_after_network_start",
            "raw_log_sha256_binding",
            "direct_exit_status_and_timestamp_binding",
            "empty_response_set_and_cas_binding",
            "sanitized_expected_and_observed_redirect_diagnostic",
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
    generation = _replace(copy.deepcopy(load_v147_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V148 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v149",
        "generation": "product-orchestration-v148",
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
        "predecessor_authority_sha256": V147_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V148_CACHE, _V148_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V148_CACHE is None or _V148_CACHE_ROOT != root:
        _V148_CACHE, _V148_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V148_CACHE)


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
        raise ValidationFailure("V148 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V148 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V148 {key} digest closure drift")
    predecessor = load_v147_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V148 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v147_snapshot(root)
    if generation.get("generation") != "product-orchestration-v148":
        raise ValidationFailure("V148 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V148 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V148 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v148"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V148 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V148 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V148 listed redirect diagnostic recovery\n\n"
        "V148 preserves immutable V147 and all thirty consumed HOST_I attempts. "
        "The V147 attempt reached the network and rejected a listed redirect identity, "
        "but the producer omitted the mismatch context. V148 advances Native V38 to V39, "
        "recipe V24 to V25, registry V23 to V24, and the output roots. It changes no "
        "acquisition row or redirect acceptance. The producer now binds sanitized expected "
        "and observed redirect context. "
        "A future capture needs separate Product V148 authority and one fresh receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v148",
        "generation": "product-orchestration-v148",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v144",
        "generation": "product-orchestration-v148",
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
        "schema": "tetra.v1.roadmap.generation-closure.v143",
        "generation": "product-orchestration-v148",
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
        b"tetra-product-orchestration-v148\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v148",
        "manifest_version": 148,
        "generation": "product-orchestration-v148",
        "active": True,
        "predecessor": {"path": V147_POINTER, "sha256": V147_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V148 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V148 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V148 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V148 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V148 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v148-stage-", dir=root))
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
            raise ValidationFailure("published V148 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v148: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
