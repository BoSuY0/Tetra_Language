#!/usr/bin/env python3
"""Render Product V147 with the Native V38 kit output-root repair."""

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
    """The V147 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V146_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v146.py"
V146_POINTER = "docs/contracts/release/v1-authority-manifest.v146.json"
V146_POINTER_SHA256 = "2b44efeffb3720ac99a778f3a1aab5f3d07a7afff5f7b568d136a21adf2e3065"
V146_SOURCE_COMMIT = "e1c876b79a27e8a2f18e808f3a4c1b77773be1cf"
SUCCESSOR_PATH = (
    "docs/architecture/native_source_capture_kit_output_root_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v38.md"
NATIVE_AUTHORITY_SHA256 = "8aa8829df9b967a16b8dd758a56588a27dd34a85b3ed89bcb953f33f37c05474"
FAILURE_PATH = (
    "reports/v1_0/provenance/native-toolchain-v38/failed-attempts/"
    "HOST_I-V146-0d0f9c90-failure.json"
)
DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v38/diagnostics/"
    "source-capture-kit-output-root-v147.v1.json"
)
KIT_LAUNCHER_PATH = "scripts/release/v1_0/native_source_capture_kit_v38.py"
KIT_LAUNCHER_TEST_PATH = (
    "tools/scriptstest/release_v10/native_source_capture_kit_v38_test.py"
)
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v38/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v38/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v24.json"
RECIPE_SHA256 = "892e410ae7981357801d771351f85a135915de3d6401e2dfcd47a82192fb73a8"
RECIPE_ID = "54597967857b7c36f517bdd03d5d84466c4e3807ad3840edef9f8a2047bfa608"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v23.json"
REGISTRY_SHA256 = "627847ed171603f50ecab4a1f10e2ac2b9ed8b4dd5fc18716c516601ded1225c"
REGISTRY_ID = "43b1282129d3ba157dd4fe076e658275327d550403a2969a62b03795dc7f4bcb"
DESTINATION_SET_SHA256 = "da1a88fb866013e00a3999550ff4cdb9549ab36b7b15de0ff60f7d8544a14e36"
ATTEMPT_ID = "HOST_I-V146-ATTEMPT-0d0f9c90-be97-49cf-ad10-12437267b85c"
TASK_ID = "V1-000A"
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v147"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v147"


def _load_module(path: Path, name: str):
    spec = importlib.util.spec_from_file_location(name, path)
    if spec is None or spec.loader is None:
        raise ValidationFailure(f"module is unavailable: {path}")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V146 = _load_module(V146_MODULE_PATH, "tetra_product_orchestration_v146_for_v147")
_BASE = _V146._BASE
_PHASE_PROJECTION = _V146._PHASE_PROJECTION
_DESCENDANTS = _V146._DESCENDANTS
V146_OUTPUT_ORDER = _V146.OUTPUT_ORDER
CONSUMED_ATTEMPT_IDS = [*_V146.CONSUMED_ATTEMPT_IDS, ATTEMPT_ID]
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v147.json",
    "docs/contracts/release/v1-roadmap-task-io.v147.json",
    "docs/contracts/release/v1-external-capabilities.v143.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v143.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v147.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v147.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v148.json",
    "docs/contracts/release/v1-roadmap-coverage.v147.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v143.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v147.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v143.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v142.json",
    "docs/plans/2026-08-28-tetra-v1-product-orchestration-v147-"
    "native-source-capture-kit-output-root-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v147.json",
    "docs/contracts/release/v1-authority-manifest.v147.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V147_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v147_native_source_capture_kit_output_root_"
    "authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted(set((
    *_V146.SOURCE_PATHS,
    V146_POINTER,
    "scripts/release/v1_0/product_orchestration_v147.py",
    "scripts/release/v1_0/validate-v1-roadmap-v147.py",
    V147_TEST_PATH,
    SUCCESSOR_PATH,
    FAILURE_PATH,
    DIAGNOSTIC_PATH,
    KIT_LAUNCHER_PATH,
    KIT_LAUNCHER_TEST_PATH,
))))
_PATH_REPLACEMENTS = dict(zip(V146_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))
REPAIR_ROWS = tuple(sorted((
    (TASK_ID, "capture_attempt", "V146_RECEIPT_CONSUMED", "V147_FRESH_RECEIPT_REQUIRED"),
    (TASK_ID, "capture_output", "NOT_CREATED", "UNCHANGED_NEW_WRITE_ONLY"),
    (TASK_ID, "kit_launcher", "STALE_NATIVE_TOOLCHAIN_V37_OUTPUT_ROOT", "REPOSITORY_OWNED_NATIVE_V38_RENDERER"),
    (TASK_ID, "latest_capture_failure_class", "REPOSITORY_LOCATOR_MISMATCH", "EXACT_KIT_BUILD_REPAIR"),
    (TASK_ID, "network_state", "NOT_STARTED", "UNCHANGED_DIRECT_ANONYMOUS_HTTPS_POLICY"),
    (TASK_ID, "recipe_registry_destination", "V38_RECIPE_V24_REGISTRY_V23", "UNCHANGED"),
)))
JOURNAL = ".product-orchestration-v147-transaction.json"
_V146_CACHE: dict[str, Any] | None = None
_V146_CACHE_ROOT: Path | None = None
_V147_CACHE: dict[str, Any] | None = None
_V147_CACHE_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V146._json_bytes(value, canonical=canonical)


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
    result = hashlib.sha256(b"tetra-v147-source-content-set\0")
    for path in SOURCE_PATHS:
        result.update(path.encode())
        result.update(b"\0")
        result.update(hashlib.sha256((root / path).read_bytes()).digest())
    return result.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V147 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if (
            not path or "\\" in path or pure.is_absolute() or ".." in pure.parts
            or str(pure) != path or not (root / path).is_file()
        ):
            raise ValidationFailure(f"V147 source path is invalid: {path}")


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
        ("product-orchestration-v146", "product-orchestration-v147"),
        ("tetra.v1.roadmap.task-graph.v146", "tetra.v1.roadmap.task-graph.v147"),
        ("tetra.v1.roadmap.task-io.v146", "tetra.v1.roadmap.task-io.v147"),
        ("tetra.v1.external-capabilities.v142", "tetra.v1.external-capabilities.v143"),
        ("tetra.v1.roadmap.evidence-contracts.v142", "tetra.v1.roadmap.evidence-contracts.v143"),
        ("tetra.v1.roadmap.proof-registry.v146", "tetra.v1.roadmap.proof-registry.v147"),
        ("tetra.v1.roadmap.proof-case-manifest.v146", GLOBAL_SCHEMA),
        ("tetra.v1.roadmap.proof-cases.v146", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v147", "tetra.v1.roadmap.invalidation-dag.v148"),
        ("tetra.v1.roadmap.coverage.v146", "tetra.v1.roadmap.coverage.v147"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v142", "tetra.v1.roadmap.local-output-contract-catalog.v143"),
        ("tetra.v1.roadmap-authority-registry.v146", "tetra.v1.roadmap-authority-registry.v147"),
        ("tetra.v1.roadmap.output-content-registry.v142", "tetra.v1.roadmap.output-content-registry.v143"),
        ("tetra.v1.roadmap.generation-closure.v141", "tetra.v1.roadmap.generation-closure.v142"),
        ("tetra.v1.authority-manifest.v146", "tetra.v1.authority-manifest.v147"),
    ):
        value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def validate_v146_snapshot(root: Path) -> None:
    global _V146_CACHE, _V146_CACHE_ROOT
    root = root.resolve(strict=True)
    if _digest(root / V146_POINTER) != V146_POINTER_SHA256:
        raise ValidationFailure("immutable Product V146 predecessor drift")
    if _V146_CACHE is None or _V146_CACHE_ROOT != root:
        generation = _V146.load_generation(root)
        _V146.validate_generation(root, generation)
        _V146_CACHE, _V146_CACHE_ROOT = generation, root


def load_v146_generation(root: Path) -> dict[str, Any]:
    validate_v146_snapshot(root)
    if _V146_CACHE is None:
        raise ValidationFailure("validated Product V146 predecessor is absent")
    return copy.deepcopy(_V146_CACHE)


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-kit-output-root-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-KIT-OUTPUT-ROOT-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR",
        "owner=V1-100",
        f"predecessor_manifest={V146_POINTER}",
        f"predecessor_sha256={V146_POINTER_SHA256}",
        f"predecessor_source_commit={V146_SOURCE_COMMIT}",
        f"root_phase={SOURCE_PHASE_ID}",
        f"capability={CAPABILITY_ID}",
        "readiness=WAITING_EXTERNAL_CAPABILITY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        f"latest_failed_attempt={ATTEMPT_ID}",
        "latest_failed_attempt_class=REPOSITORY_LOCATOR_MISMATCH",
        "latest_failed_attempt_analysis=SOURCE_CAPTURE_KIT_STALE_OUTPUT_ROOT",
        "latest_failed_attempt_network=NOT_STARTED",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_output=NOT_CREATED",
        f"latest_failed_attempt_evidence={FAILURE_PATH}",
        f"latest_failed_attempt_evidence_sha256={_digest(ROOT / FAILURE_PATH)}",
        f"repair_diagnostic={DIAGNOSTIC_PATH}",
        f"repair_diagnostic_sha256={_digest(ROOT / DIAGNOSTIC_PATH)}",
        f"kit_launcher_renderer={KIT_LAUNCHER_PATH}",
        f"kit_launcher_renderer_sha256={_digest(ROOT / KIT_LAUNCHER_PATH)}",
        "kit_launcher_change=REPOSITORY_OWNED_EXACT_NATIVE_V38_OUTPUT_ROOTS",
        f"intel_output={INTEL_OUTPUT}",
        f"amd_output={AMD_OUTPUT}",
        f"recipe={RECIPE_PATH}",
        f"recipe_sha256={RECIPE_SHA256}",
        f"recipe_id={RECIPE_ID}",
        f"command_registry={REGISTRY_PATH}",
        f"command_registry_id={REGISTRY_ID}",
        f"destination_set_sha256={DESTINATION_SET_SHA256}",
        "native_authority_change=NONE_KEEP_V38",
        "recipe_registry_destination_change=NONE",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_PRODUCT_V147_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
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
        "# Native source capture kit output-root authority successor\n\n"
        "Product V147 preserves immutable Product V146 and all twenty-nine consumed "
        "HOST_I attempts. The one V146 attempt failed before receipt load, output "
        "creation, DNS, or network access because its copied kit launcher still selected "
        "the Native V37 output root. The active Native V38 runner rejected that stale "
        "locator. The receipt remains permanently consumed.\n\n"
        "The repair adds one repository-owned V38 kit launcher renderer. It selects only "
        "the exact V38 Intel and AMD roots already required by the active runner. Native "
        "V38, recipe V24, registry V23, source identities, and transport policy do not "
        "change. A future Intel attempt needs separate Product V147 authority and one "
        "fresh independently verified non-fixture receipt. AMD still waits for Intel "
        "success. No publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_KIT_OUTPUT_ROOT_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_KIT_OUTPUT_ROOT_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_KIT_OUTPUT_ROOT_REPAIR_ROWS_V1 -->\n```text\n"
        + rows
        + "```\n<!-- END TETRA_V1_KIT_OUTPUT_ROOT_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V147 decision bytes differ from renderer")


def _load_canonical(path: Path) -> dict[str, Any]:
    raw = path.read_bytes()
    value = json.loads(raw)
    if raw != json.dumps(value, ensure_ascii=False, sort_keys=True, separators=(",", ":")).encode() + b"\n":
        raise ValidationFailure(f"noncanonical V147 evidence: {path}")
    return value


def _validate_source_semantics(root: Path) -> None:
    failure = _load_canonical(root / FAILURE_PATH)
    diagnostic = _load_canonical(root / DIAGNOSTIC_PATH)
    if (
        failure.get("capability_receipt_attempt_id") != ATTEMPT_ID
        or failure.get("failure_class") != "REPOSITORY_LOCATOR_MISMATCH"
        or failure.get("requested_output_root") != "reports/v1_0/provenance/native-toolchain-v37/source-intel"
        or failure.get("expected_output_root") != INTEL_OUTPUT
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("network_capture_started") is not False
        or failure.get("capture_output_created") is not False
        or failure.get("amd_capture_started") is not False
    ):
        raise ValidationFailure("V146 failed-attempt evidence drift")
    if (
        diagnostic.get("failure_run_log_sha256") != failure.get("run_log_sha256")
        or diagnostic.get("failure_class") != failure.get("failure_class")
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("qualification_evidence") is not False
    ):
        raise ValidationFailure("V147 kit diagnosis drift")
    launcher = _load_module(root / KIT_LAUNCHER_PATH, "native_source_capture_kit_v38_for_v147")
    rendered = launcher.render_run_site().decode()
    if (
        launcher.INTEL_OUTPUT != INTEL_OUTPUT or launcher.AMD_OUTPUT != AMD_OUTPUT
        or INTEL_OUTPUT not in rendered or AMD_OUTPUT not in rendered
        or "native-toolchain-v37/source-intel" in rendered
        or "native-toolchain-v37/source-amd" in rendered
    ):
        raise ValidationFailure("V147 authoritative kit launcher drift")
    runner = (root / RUNNER_PATH).read_text()
    if f'intelOutput      = "{INTEL_OUTPUT}"' not in runner or f'amdOutput        = "{AMD_OUTPUT}"' not in runner:
        raise ValidationFailure("V147 active runner output-root drift")
    if _digest(root / RECIPE_PATH) != RECIPE_SHA256:
        raise ValidationFailure("V147 preserved recipe drift")
    if _digest(root / REGISTRY_PATH) != "627847ed171603f50ecab4a1f10e2ac2b9ed8b4dd5fc18716c516601ded1225c":
        raise ValidationFailure("V147 preserved registry drift")


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v147"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V38",
        "integration_state": "ACTIVE_V38_KIT_OUTPUT_ROOT_RECOVERY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v147",
        "task_io": "tetra.v1.roadmap.task-io.v147",
        "capabilities": "tetra.v1.external-capabilities.v143",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v143",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v147",
        "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v147",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v143",
    }
    for key, schema in schemas.items():
        generation[key].update({"schema": schema, "generation": "product-orchestration-v147"})


def _repair_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    requirements = copy.deepcopy(task["evidence_requirements"])
    requirements[3] = (
        "All twenty-nine preserved HOST_I failures include the consumed V146 kit "
        "output-root mismatch; every receipt is permanently consumed and no same-generation retry occurred."
    )
    requirements[-1] = (
        "The V146 Intel receipt is consumed. A future Product V147 Intel capture needs "
        "separate authority and one fresh independently verified receipt. The source kit "
        "must use the repository-owned V38 launcher bytes. AMD must not start until Intel succeeds."
    )
    requirements.insert(5, (
        "The V146 kit failure preserves REPOSITORY_LOCATOR_MISMATCH, the requested V37 "
        "root, the expected V38 root, direct exit status and timestamps, and proves no "
        "receipt load, output creation, DNS resolution, network connection, retry, or AMD capture."
    ))
    task["evidence_requirements"] = requirements
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    for path in (FAILURE_PATH, DIAGNOSTIC_PATH, KIT_LAUNCHER_PATH, KIT_LAUNCHER_TEST_PATH):
        marker = "G:" + path
        if marker not in detail["files"]:
            detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume the exact Native V38 recipe V24, command registry V23 and destination "
        "set without changing source or transport authority. Preserve all twenty-nine "
        "consumed HOST_I attempts. The V146 attempt failed before receipt load or network "
        "access because its copied kit launcher selected the V37 output root. Build every "
        "successor kit with the repository-owned V38 launcher renderer and verify its exact "
        "bytes before receipt issuance. The current task permits no capture. A future task "
        "needs separate authority and one fresh receipt. Do not start AMD before Intel succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run a second capture in this task. "
        "Do not hand-copy or hand-edit the kit launcher. Do not select a V37 output root, "
        "change Native V38 recipe, registry, destination, network, source, hash, or authentication "
        "authority, use a fixture, proxy, credential, repository mount, ambient trust root, retry, "
        "or start AMD before Intel succeeds. Do not publish externally."
    )
    detail["done"] = (
        "A future real Intel capture kit contains the exact repository-owned V38 launcher, "
        "uses the V38 Intel root accepted by the active runner, and binds a fresh receipt. "
        "The V146 failure remains sealed and every negative remains fail-closed."
    )
    capability = next(
        row for row in generation["capabilities"]["capabilities"]
        if row["capability_id"] == CAPABILITY_ID
    )
    capability["freshness"] = (
        "one unexpired single-attempt receipt and one capture generation per site; the V146 "
        "kit output-root failure consumed its receipt; the current task allowance is exhausted; "
        "any future Product V147 Intel capture requires separate authority and one fresh "
        "independently verified receipt; no retry or replay; AMD waits for Intel success"
    )
    capability["dispatch_requirement"] += (
        "; the source kit run-site launcher must equal the repository-owned Native V38 renderer "
        "and select only the exact active V38 site output root"
    )
    if "source-capture-kit-output-root-drift" not in capability["invalidation"]:
        capability["invalidation"].append("source-capture-kit-output-root-drift")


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
        "generation": "product-orchestration-v147",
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
        "successor_id": "NATIVE_SOURCE_CAPTURE_KIT_OUTPUT_ROOT_AUTHORITY_SUCCESSOR_V1",
        "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID,
        "source_phase_ids": list(SOURCE_PHASE_IDS),
        "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_V146_KIT_LAUNCHER_SELECTED_STALE_V37_OUTPUT_ROOT",
        "observed_failure_codes": ["REPOSITORY_LOCATOR_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": ATTEMPT_ID,
        "latest_failed_capture_attempt_id_state": "NO_CAPTURE_RECEIPT_CREATED_USE_CONSUMED_CAPABILITY_ATTEMPT_ID",
        "latest_failed_attempt_capture_class": "REPOSITORY_LOCATOR_MISMATCH",
        "latest_failed_attempt_analysis": "SOURCE_CAPTURE_KIT_STALE_OUTPUT_ROOT",
        "latest_failed_attempt_network_started": False,
        "latest_failed_attempt_response_set_state": "NOT_CREATED",
        "latest_failed_attempt_transport_state": "NOT_STARTED",
        "latest_failed_attempt_cas_state": "NOT_CREATED",
        "latest_failed_attempt_source_identity_state": "NOT_OBSERVED",
        "latest_failed_attempt_source_archive_state": "NOT_REQUESTED",
        "failed_attempt_receipt_state": "ALL_TWENTY_NINE_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": ["SOURCE_KIT:scripts/run-site.sh"],
        "mismatched_output_locators": ["reports/v1_0/provenance/native-toolchain-v37/source-intel"],
        "decision_successor_path": SUCCESSOR_PATH,
        "predecessor_source_commit": V146_SOURCE_COMMIT,
        "predecessor_authority_sha256": V146_POINTER_SHA256,
        "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(),
        "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "KIT_LAUNCHER_SELECTS_EXACT_ACTIVE_V38_OUTPUT_ROOT",
        "producer_change": "NONE_KEEP_NATIVE_V38",
        "recipe_change": "NONE_KEEP_V24",
        "producer_acceptance_change": "NONE",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "NONE_KEEP_V38_ACTIVE_WITH_V37_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class",
            "stale_kit_output_root",
            "receipt_consumed_before_network",
            "raw_log_sha256_binding",
            "direct_exit_status_and_timestamp_binding",
            "repository_owned_kit_launcher",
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
    generation = _replace(copy.deepcopy(load_v146_generation(root)))
    _set_generation_identity(generation)
    _repair_contract(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0:
        raise ValidationFailure("V147 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v148",
        "generation": "product-orchestration-v147",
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
        "predecessor_authority_sha256": V146_POINTER_SHA256,
        "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V147_CACHE, _V147_CACHE_ROOT
    root = root.resolve(strict=True)
    if _V147_CACHE is None or _V147_CACHE_ROOT != root:
        _V147_CACHE, _V147_CACHE_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V147_CACHE)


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
        raise ValidationFailure("V147 selector identity mismatch: " + ", ".join(issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches:
        raise ValidationFailure("V147 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation)
    _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]:
            raise ValidationFailure(f"V147 {key} digest closure drift")
    predecessor = load_v146_generation(root)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V147 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v146_snapshot(root)
    if generation.get("generation") != "product-orchestration-v147":
        raise ValidationFailure("V147 generation identity mismatch")
    transition = generation["transition_policy"]
    if (
        transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS
        or transition.get("authority_repair_current_task_capture_authorized") is not False
        or transition.get("authority_repair_fresh_receipt_required") is not True
    ):
        raise ValidationFailure("V147 transition readiness drift")
    _validate_source_semantics(root)
    _validate_proof_closure(root, generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    if generation["invalidation"].get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V147 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(
        row for row in generation["proof_cases"]["task_case_manifests"]
        if row["task_id"] == "V1-023I"
    )
    if (
        scoped.get("schema") != SCOPED_SCHEMA
        or scoped.get("generation") != "product-orchestration-v147"
        or scoped.get("task_case_manifests") != [scoped_manifest]
    ):
        raise ValidationFailure("V147 scoped proof registry drift")
    if generation != _build_generation(root):
        raise ValidationFailure("V147 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V147 kit output-root recovery\n\n"
        "V147 preserves immutable V146 and all twenty-nine consumed HOST_I attempts. "
        "The V146 attempt failed before network access because the copied kit launcher "
        "selected the V37 output root. V147 keeps Native V38, recipe V24, registry V23, "
        "and the destination set unchanged. It adds one repository-owned V38 kit launcher "
        "renderer and requires exact launcher verification before future receipt issuance. "
        "A future capture needs separate Product V147 authority and one fresh receipt. "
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
        "schema": "tetra.v1.roadmap-authority-registry.v147",
        "generation": "product-orchestration-v147",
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
        "schema": "tetra.v1.roadmap.output-content-registry.v143",
        "generation": "product-orchestration-v147",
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
        "schema": "tetra.v1.roadmap.generation-closure.v142",
        "generation": "product-orchestration-v147",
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
        b"tetra-product-orchestration-v147\0"
        + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])
    ).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v147",
        "manifest_version": 147,
        "generation": "product-orchestration-v147",
        "active": True,
        "predecessor": {"path": V146_POINTER, "sha256": V146_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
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
        raise ValidationFailure("partial or reordered V147 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]:
            continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True):
            raise ValidationFailure(f"noncanonical V147 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        expected = {
            "path": path,
            "bytes_u64": str(len(outputs[path])),
            "sha256": hashlib.sha256(outputs[path]).hexdigest(),
        }
        if row != expected:
            raise ValidationFailure(f"mixed or stale V147 member: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True)
    outputs = _render_outputs(root)
    _validate_output_bytes(root, outputs)
    output_count = len(outputs)
    generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale:
            raise ValidationFailure("authoritative V147 successor differs: " + ", ".join(stale))
        del outputs
        gc.collect()
        generation = load_generation(root)
        validate_generation(root, generation)
        readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists():
        raise ValidationFailure("pending V147 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v147-stage-", dir=root))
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
            raise ValidationFailure("published V147 member differs: " + ", ".join(stale))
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
        print(f"product-orchestration-v147: {error}", file=os.sys.stderr)
        return 1
    print(json.dumps(result, sort_keys=True))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
