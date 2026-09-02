#!/usr/bin/env python3
"""Render V122 with complete live-bootstrap VCS identity authority."""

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
    """The V122 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V121_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v121.py"
V121_POINTER = "docs/contracts/release/v1-authority-manifest.v121.json"
V121_POINTER_SHA256 = "1de166cd8364ab3969f30efaf45615d3f8f4e381512dceb5a25fbf06cfd36937"
V121_SOURCE_COMMIT = "e8e8db70dc55519db61eec8befdfaa29114ce0da"
SUCCESSOR_PATH = "docs/architecture/native_source_capture_live_bootstrap_identity_repair_authority_successor_v1.md"
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v20.md"
NATIVE_AUTHORITY_SHA256 = "d03e45ac0137e733d6e51acc074dae98bb91c442cf32ed1708beecf3e4b6f605"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
V118_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v16/failed-attempts/HOST_I-ATTEMPT-453023ed_failure.json"
V119_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v16/failed-attempts/HOST_I-V119-ed42baee-failure.json"
V120_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v18/failed-attempts/HOST_I-V120-4d43d1de-failure.json"
V121_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v18/failed-attempts/HOST_I-V121-54976a0f-failure.json"
REDIRECT_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v18/diagnostics/debian-snapshot-redirects.v1.json"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
PREDECESSOR_INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v18/source-intel"
PREDECESSOR_AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v18/source-amd"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v20/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v20/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v6.json"
RECIPE_SHA256 = "a1c3f1dd8b267e020e884dc0ac5c763fba4160252cdc72461e1751c93c508c83"
RECIPE_ID = "706dbb7013dc21e01ef36f801b244c79f650661416a53853ab0b0023a5c8b0ca"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v5.json"
REGISTRY_SHA256 = "d717d6ac33b9d70b6e0b6e088bd08f4e39f0900a2eda5d85ee9d04cf84cb5bc3"
REGISTRY_ID = "89a7f7776d18c08a77c80237eb97d6150a107f5af2a7213f54eda590998c8208"
DESTINATION_SET_SHA256 = "c284137bd62b9fbe8ccbb64beb29905309d20fde0dbea0a032f0410c3d8e161e"
CONSUMED_ATTEMPT_IDS = [
    "HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e",
    "HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809",
    "HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f",
    "HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb",
]
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
TASK_ID = "V1-000A"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v122"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v122"


def _load_v121_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v121_for_v122", V121_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V121 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V121 = _load_v121_module()
_BASE = _V121._BASE
_PHASE_PROJECTION = _V121._PHASE_PROJECTION
_DESCENDANTS = _V121._DESCENDANTS
V121_OUTPUT_ORDER = _V121.OUTPUT_ORDER
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v122.json",
    "docs/contracts/release/v1-roadmap-task-io.v122.json",
    "docs/contracts/release/v1-external-capabilities.v121.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v121.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v122.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v122.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v124.json",
    "docs/contracts/release/v1-roadmap-coverage.v122.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v121.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v122.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v121.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v120.json",
    "docs/plans/2026-08-26-tetra-v1-product-orchestration-v122-native-source-capture-live-bootstrap-identity-repair-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v122.json",
    "docs/contracts/release/v1-authority-manifest.v122.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V121_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v121_native_source_capture_stage_role_repair_authority_successor_test.py"
)
V122_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v122_native_source_capture_live_bootstrap_identity_repair_authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted((
    V121_POINTER,
    "scripts/release/v1_0/product_orchestration_v121.py",
    "scripts/release/v1_0/validate-v1-roadmap-v121.py",
    V121_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v122.py",
    "scripts/release/v1_0/validate-v1-roadmap-v122.py",
    V122_TEST_PATH,
    SUCCESSOR_PATH,
    "docs/architecture/native_toolchain_capsule_v2.md",
    "docs/architecture/native_toolchain_capsule_v17.md",
    "docs/architecture/native_toolchain_capsule_v18.md",
    "docs/architecture/native_toolchain_capsule_v19.md",
    NATIVE_AUTHORITY_PATH,
    "docs/architecture/native_toolchain_capsule_v9.md",
    "docs/architecture/native_toolchain_capsule_v13.md",
    "docs/architecture/native_toolchain_capsule_v16.md",
    "docs/contracts/release/external-capability-receipt.v1.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v5.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v6.schema.json",
    "docs/contracts/release/native-command-source-registry.v4.schema.json",
    "docs/contracts/release/native-command-source-registry.v5.schema.json",
    "docs/release/v1_0/native-bootstrap-recipe.v5.json",
    "docs/release/v1_0/native-command-source-registry.v4.json",
    RECIPE_PATH,
    REGISTRY_PATH,
    "scripts/release/v1_0/native_toolchain_v18_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v20_source_capture.py",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/scriptstest/release_v10/native_toolchain_v18_source_capture_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v19_source_stage_role_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v20_live_bootstrap_identity_successor_test.py",
    "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    "tools/cmd/capture-native-bootstrap-sources/main.go",
    "tools/cmd/capture-native-bootstrap-sources/main_test.go",
    "tools/cmd/capture-native-bootstrap-sources/derivation_test.go",
    "tools/cmd/verify-native-bootstrap-capture/main.go",
    "tools/cmd/verify-native-bootstrap-capture/main_test.go",
    RUNNER_PATH,
    RUNNER_TEST_PATH,
    V118_FAILURE_PATH,
    V119_FAILURE_PATH,
    V120_FAILURE_PATH,
    V121_FAILURE_PATH,
    REDIRECT_DIAGNOSTIC_PATH,
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/plan_algorithms.go",
    "tools/internal/nativebootstrapverify/plan_replay.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
)))
_PATH_REPLACEMENTS = dict(zip(V121_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

TDD_0 = [
    "go", "test", "-buildvcs=false", "./tools/cmd/capture-native-bootstrap-sources",
    "./tools/cmd/verify-native-bootstrap-capture", "./tools/cmd/run-native-bootstrap-source-capture",
    "./tools/internal/nativebootstrapverify", "-count=1",
]
OLD_TDD_1 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_I", "--capability-receipt",
    "${TETRA_INTEL_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", PREDECESSOR_INTEL_OUTPUT,
]
TDD_1 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_I", "--capability-receipt",
    "${TETRA_INTEL_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", INTEL_OUTPUT,
]
OLD_TDD_2 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_A", "--capability-receipt",
    "${TETRA_AMD_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", PREDECESSOR_AMD_OUTPUT,
]
TDD_2 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "capture-site", "--site", "HOST_A", "--capability-receipt",
    "${TETRA_AMD_CAPABILITY_RECEIPT}", "--keyring", "${TETRA_DEBIAN_KEYRING}",
    "--output-root", AMD_OUTPUT,
]
OLD_TDD_3 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "verify-pair", "--intel-root", PREDECESSOR_INTEL_OUTPUT,
    "--amd-root", PREDECESSOR_AMD_OUTPUT,
]
TDD_3 = [
    "go", "run", "-buildvcs=false", "./tools/cmd/run-native-bootstrap-source-capture",
    "verify-pair", "--intel-root", INTEL_OUTPUT,
    "--amd-root", AMD_OUTPUT,
]
OLD_FOCUSED = [
    "go test -buildvcs=false ./tools/cmd/capture-native-bootstrap-sources ./tools/cmd/verify-native-bootstrap-capture ./tools/cmd/run-native-bootstrap-source-capture ./tools/internal/nativebootstrapverify -count=1",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_I --capability-receipt <intel-receipt> --keyring <debian-keyring> --output-root {PREDECESSOR_INTEL_OUTPUT}",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_A --capability-receipt <amd-receipt> --keyring <debian-keyring> --output-root {PREDECESSOR_AMD_OUTPUT}",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture verify-pair --intel-root {PREDECESSOR_INTEL_OUTPUT} --amd-root {PREDECESSOR_AMD_OUTPUT}",
]
FOCUSED = [
    "go test -buildvcs=false ./tools/cmd/capture-native-bootstrap-sources ./tools/cmd/verify-native-bootstrap-capture ./tools/cmd/run-native-bootstrap-source-capture ./tools/internal/nativebootstrapverify -count=1",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_I --capability-receipt <intel-receipt> --keyring <debian-keyring> --output-root {INTEL_OUTPUT}",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture capture-site --site HOST_A --capability-receipt <amd-receipt> --keyring <debian-keyring> --output-root {AMD_OUTPUT}",
    f"go run -buildvcs=false ./tools/cmd/run-native-bootstrap-source-capture verify-pair --intel-root {INTEL_OUTPUT} --amd-root {AMD_OUTPUT}",
]

REPAIR_ROWS_SHA256 = "c8dde59806db2f3bf93bf80c24a8e3833d828929a2109ac302825c2e774774bf"
SOURCE_PATH_SET_SHA256 = "b60b4a62a54675059f51b01fb4203fc28c0d320374cbab4cff4f0bcbbf3c4028"
JOURNAL = ".product-orchestration-v122-transaction.json"
_V121_GENERATION_CACHE: dict[str, Any] | None = None
_V121_GENERATION_ROOT: Path | None = None
_V122_GENERATION_CACHE: dict[str, Any] | None = None
_V122_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V121._json_bytes(value, canonical=canonical)


def _matches_output(path: Path, expected: bytes) -> bool:
    return path.is_file() and path.read_bytes() == expected


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=True).encode()).hexdigest()


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows = (
        (TASK_ID, "live_bootstrap_vcs", "PEELED_COMMIT_AND_TREE_EMPTY", "FROZEN_COMMIT_AND_TREE_BOUND"),
        (TASK_ID, "recipe_registry_destination", "V18_RECIPE_V5_REGISTRY_V4", "V20_RECIPE_V6_REGISTRY_V5"),
        (TASK_ID, "capture_consumer_schema_role", "RECIPE_V5", "RECIPE_V6"),
        (TASK_ID, "output_roots", "NATIVE_TOOLCHAIN_V18", "NATIVE_TOOLCHAIN_V20"),
        (TASK_ID, "failed_attempt", "V118_V119_V120", "V118_V119_V120_V121_PRESERVED"),
        (TASK_ID, "latest_failure", "SOURCE_ARTIFACT_DIGEST_MISMATCH", "SOURCE_SIGNATURE_INVALID_MISSING_PEELED_COMMIT"),
        (TASK_ID, "failed_attempt_receipt", "THREE_CONSUMED", "FOUR_CONSUMED_AND_FORBIDDEN"),
        (TASK_ID, "recovery_authority", "V121_RETRY", "V122_FRESH_RECEIPT_GENERATION"),
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()


def _repair_rows_digest() -> str:
    return hashlib.sha256("".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()).hexdigest()


def _path_set_digest() -> str:
    return hashlib.sha256("".join(path + "\n" for path in SOURCE_PATHS).encode()).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v122-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode()); digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V122 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if not path or "\\" in path or pure.is_absolute() or ".." in pure.parts or str(pure) != path or not (root / path).is_file():
            raise ValidationFailure(f"V122 source path is invalid: {path}")


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-live-bootstrap-identity-repair-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-LIVE-BOOTSTRAP-IDENTITY-REPAIR-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR", "owner=V1-100",
        f"predecessor_manifest={V121_POINTER}", f"predecessor_sha256={V121_POINTER_SHA256}",
        f"predecessor_source_commit={V121_SOURCE_COMMIT}", f"root_phase={SOURCE_PHASE_ID}",
        f"next_ready_phase={NEXT_READY_PHASE}", "readiness=WAITING_EXTERNAL_CAPABILITY",
        f"capability={CAPABILITY_ID}", "site_count=2", "site_profiles=HOST_I,HOST_A",
        "capture_argv_profile=FD_3_4_5_TO_6_7_8", "verify_argv_profile=FD_3_THROUGH_11",
        "network_policy=DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "fixture_receipts=FORBIDDEN",
        "input_descriptor_access=SEALED_READ_ONLY_REOPEN",
        "output_descriptor_access=NEW_WRITE_ONLY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt=54976a0f2d2672fa99467f667759116cdf43925ef00100fa987509f715bfbbdf",
        "latest_failed_attempt_failure=SOURCE_SIGNATURE_INVALID:WebPKI_VCS_identity_missing_peeled_commit",
        "latest_failed_attempt_network=STARTED", "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_response_set=EMPTY", "latest_failed_attempt_cas=EMPTY",
        f"native_authority={NATIVE_AUTHORITY_PATH}", f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        "recovery_receipt=FRESH_EXTERNAL_RECEIPT_REQUIRED",
        "distinct_lease_attempt_independence_domains=REQUIRED",
        f"recipe={RECIPE_PATH}", f"recipe_sha256={RECIPE_SHA256}", f"recipe_id={RECIPE_ID}",
        f"command_registry={REGISTRY_PATH}", f"command_registry_sha256={REGISTRY_SHA256}",
        f"command_registry_id={REGISTRY_ID}", f"destination_set_sha256={DESTINATION_SET_SHA256}",
        "live_bootstrap_commit=9a268c4c39cae952b268bc86da342be2175f03d4",
        "live_bootstrap_tree=a1cdd49e41776ce150b790fe18f93c7611a142ae",
        f"intel_output={INTEL_OUTPUT}", f"amd_output={AMD_OUTPUT}",
        "ca_bundle=tools/roadmapexec/capsule/ca/ca-bundle.pem",
        "ca_bundle_sha256=d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
        "debian_keyring_sha256=506b815cbb32d9b6066b4a2aa524071e071761e7e7f68c3ac74f3061ba852017",
        "external_publication=NOT_AUTHORIZED", f"source_path_count={len(SOURCE_PATHS)}",
        f"source_path_set_sha256={SOURCE_PATH_SET_SHA256}", f"repair_row_count={len(REPAIR_ROWS)}",
        f"repair_row_set_sha256={REPAIR_ROWS_SHA256}", "",
    ))


def _repair_rows_projection() -> str:
    return "".join("|".join(row) + "\n" for row in REPAIR_ROWS)


def _decision_text() -> str:
    return (
        "# Native source capture live-bootstrap identity repair authority successor\n\n"
        "V122 preserves immutable V121 and all four consumed HOST_I attempts.\n"
        "The V121 HOST_I attempt reached the network once and failed with\n"
        "`SOURCE_SIGNATURE_INVALID: WebPKI VCS identity missing: peeled_commit`.\n"
        "Its response set and CAS stayed empty. Recipe V5 selected the exact live-bootstrap commit\n"
        "but omitted the peeled commit and tree required by its WebPKI plus VCS profile.\n"
        "V122 selects Native V20. Recipe V6 binds the already frozen commit and tree. Command\n"
        "registry V5 moves only capture and pair verification to the V6 schema role. The destination\n"
        "set and output roots advance with those identities. V122 does not mutate V18, V19, or V121.\n"
        "A fresh external receipt is mandatory for the corrected HOST_I generation.\n"
        "The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,\n"
        "ambient trust store, or retry.\n"
        "The two site receipts must bind distinct lease, attempt, and independence-domain identities.\n"
        "V1-000A evidence is the invalidation root and waits for the two external site receipts.\n"
        "No fixture is promotion evidence.\nNo external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_NATIVE_SOURCE_CAPTURE_LIVE_BOOTSTRAP_IDENTITY_REPAIR_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_NATIVE_SOURCE_CAPTURE_LIVE_BOOTSTRAP_IDENTITY_REPAIR_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_NATIVE_SOURCE_CAPTURE_LIVE_BOOTSTRAP_IDENTITY_REPAIR_ROWS_V1 -->\n```text\n"
        + _repair_rows_projection()
        + "```\n<!-- END TETRA_V1_NATIVE_SOURCE_CAPTURE_LIVE_BOOTSTRAP_IDENTITY_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256 or _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V122 frozen source or repair digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V122 decision bytes differ from renderer")


def validate_v121_snapshot(root: Path) -> None:
    global _V121_GENERATION_CACHE, _V121_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V121_POINTER).read_bytes()).hexdigest() != V121_POINTER_SHA256:
        raise ValidationFailure("immutable Product V121 predecessor drift")
    if _V121_GENERATION_CACHE is None or _V121_GENERATION_ROOT != root:
        generation = _V121.load_generation(root)
        _V121_GENERATION_CACHE, _V121_GENERATION_ROOT = generation, root


def load_v121_generation(root: Path) -> dict[str, Any]:
    validate_v121_snapshot(root)
    if _V121_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V121 predecessor is absent")
    return copy.deepcopy(_V121_GENERATION_CACHE)


def _replace(value: Any) -> Any:
    if isinstance(value, dict):
        for key in tuple(value): value[key] = _replace(value[key])
        return value
    if isinstance(value, list):
        for index in range(len(value)): value[index] = _replace(value[index])
        return value
    if not isinstance(value, str): return value
    for old, new in _PATH_REPLACEMENTS.items(): value = value.replace(old, new)
    for old, new in (
        ("product-orchestration-v121", "product-orchestration-v122"),
        ("tetra.v1.roadmap.task-graph.v121", "tetra.v1.roadmap.task-graph.v122"),
        ("tetra.v1.roadmap.task-io.v121", "tetra.v1.roadmap.task-io.v122"),
        ("tetra.v1.external-capabilities.v120", "tetra.v1.external-capabilities.v121"),
        ("tetra.v1.roadmap.evidence-contracts.v120", "tetra.v1.roadmap.evidence-contracts.v121"),
        ("tetra.v1.roadmap.proof-registry.v121", "tetra.v1.roadmap.proof-registry.v122"),
        ("tetra.v1.roadmap.proof-case-manifest.v121", "tetra.v1.roadmap.proof-case-manifest.v122"),
        ("tetra.v1.roadmap.proof-cases.v121", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v123", "tetra.v1.invalidation-graph.v124"),
        ("tetra.v1.roadmap.coverage.v121", "tetra.v1.roadmap.coverage.v122"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v120", "tetra.v1.roadmap.local-output-contract-catalog.v121"),
        ("tetra.v1.roadmap-authority-registry.v121", "tetra.v1.roadmap-authority-registry.v122"),
        ("tetra.v1.roadmap.output-content-registry.v120", "tetra.v1.roadmap.output-content-registry.v121"),
        ("tetra.v1.roadmap.generation-closure.v119", "tetra.v1.roadmap.generation-closure.v120"),
        ("tetra.v1.authority-manifest.v121", "tetra.v1.authority-manifest.v122"),
    ): value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v122"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V20",
        "integration_state": "ACTIVE_LIVE_BOOTSTRAP_VCS_IDENTITY_REPAIR",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v122", "task_io": "tetra.v1.roadmap.task-io.v122",
        "capabilities": "tetra.v1.external-capabilities.v121", "evidence": "tetra.v1.roadmap.evidence-contracts.v121",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v122", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v122",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v121",
    }
    for key, schema in schemas.items(): generation[key].update({"schema": schema, "generation": "product-orchestration-v122"})


def _repair_task_contract(generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"])
    repairs = {
        "V1-000A.tdd.0": (TDD_0, TDD_0, []),
        "V1-000A.tdd.1": (OLD_TDD_1, TDD_1, ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"]),
        "V1-000A.tdd.2": (OLD_TDD_2, TDD_2, ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"]),
        "V1-000A.tdd.3": (OLD_TDD_3, TDD_3, []),
    }
    for command_id, (old, new, environment) in repairs.items():
        command = next(row for row in task["commands"] if row["id"] == command_id)
        if command["argv"] != old: raise ValidationFailure(f"V122 predecessor {command_id} drift")
        command["argv"], command["environment_refs"] = copy.deepcopy(new), environment
    task["evidence_requirements"] = [
        "The HOST_I V20-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The HOST_A V20-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The two capability receipts have distinct lease, attempt and independence-domain identities and bind recipe V6, command registry V5, the exact V20 destination set, no-proxy network policy and credential/repository absence proofs.",
        "The four preserved HOST_I failures prove sealed-input rejection before network access, an unlisted redirect, a source-stage role mismatch, and a missing live-bootstrap peeled commit after network start; every receipt is permanently consumed.",
        "Recipe V6 preserves the V18 Debian paths and V19 stage-role repair and binds the live-bootstrap ref and peeled commit to 9a268c4c39cae952b268bc86da342be2175f03d4 and its tree to a1cdd49e41776ce150b790fe18f93c7611a142ae.",
        "Command registry V5 advances only capture and pair-verification recipe schema roles from V5 to V6 and preserves all other executable rows.",
        "The launcher passes sealed recipe, CA and keyring inputs through read-only descriptors and creates every regular producer and verifier output through a new write-only descriptor.",
        "The independent fd3-through-fd11 verifier publishes the exact final source lock and pair-validation artifacts only after both candidate locks and CAS roots agree.",
        "No consumed receipt, same-generation retry, fixture, legacy path grammar, proxy, credential, repository mount, ambient trust root, second DNS resolution or retry is promotion evidence.",
    ]
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != OLD_FOCUSED or "manifest-bound launcher" not in detail["implement"][2]:
        raise ValidationFailure("V122 predecessor V1-000A authored route drift")
    detail["focused"] = copy.deepcopy(FOCUSED)
    for path in (
        RUNNER_PATH, RUNNER_TEST_PATH, V119_FAILURE_PATH, V120_FAILURE_PATH,
        V121_FAILURE_PATH,
        REDIRECT_DIAGNOSTIC_PATH,
        NATIVE_AUTHORITY_PATH, RECIPE_PATH, REGISTRY_PATH,
        "scripts/release/v1_0/native_toolchain_v20_source_capture.py",
        "tools/scriptstest/release_v10/native_toolchain_v20_live_bootstrap_identity_successor_test.py",
        "tools/cmd/capture-native-bootstrap-sources/main.go",
        "tools/cmd/capture-native-bootstrap-sources/main_test.go",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    ):
        marker = "G:" + path
        if marker not in detail["files"]: detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume only WK-EXE-06's authenticated BootstrapTrustBundleV2, the exact V20 recipe V6, command registry V5 and destination set, and the Native V20 identity-repair authority. "
        "Acquire two real current CAP-NATIVE-SOURCE-CAPTURE-V1 receipts for HOST_I and HOST_A with distinct lease, attempt and independence-domain identities. "
        "Use direct anonymous HTTPS with no proxy. Require the exact frozen live-bootstrap ref, peeled commit, and tree. When an authenticated object's verified digest equals its source row's exact digest, classify the staged object as SOURCE_ARCHIVE before digest deduplication; retain every unrelated object role. The manifest-bound launcher verifies the receipts and frozen CA/keyring bytes, reopens sealed recipe/CA/keyring fds 3/4/5 read-only, passes the empty CAS directory on fd 6, and creates the receipt/response outputs on write-only fds 7/8. "
        "After both site trees exist, invoke the independent verifier with exact input fds 3 through 7 and output fds 8 through 11. Publish the final source lock only after candidate-lock and CAS equality succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or pass a producer or verifier input read-write or output read-write. Do not leave the live-bootstrap peeled commit or tree empty, infer a VCS identity from the network, normalize a stage whose verified digest differs from the source row, change recipe V6 or registry V5, use recipe V5, an unlisted redirect, an uncompressed Debian index path, the legacy path-based capture grammar, a fixture receipt, proxy, credential helper, repository mount, ambient trust store, mutable mirror, second DNS lookup, inferred URL, retry, package script, shell extractor or compiler-produced source byte. "
        "Do not accept producer PASS text or publish externally."
    )
    detail["done"] = (
        "Both real independent site trees bind exact V9/V18/V19/V20 fd-only capture objects, recipe V6, command registry V5, capability receipts, read-only sealed inputs, new write-only outputs and immutable CAS roots. "
        "The independent pair verifier publishes one source lock only after full semantic agreement. Every negative remains fail-closed."
    )


def _repair_capability(generation: dict[str, Any]) -> None:
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if "no proxy" not in capability["dispatch_requirement"] or capability["kind"] != "two-site-fd-only-literal-source-capture":
        raise ValidationFailure("V122 predecessor source-capture capability drift")
    capability.update({
        "kind": "two-site-fd-only-literal-source-capture",
        "dispatch_requirement": (
            "exactly two real current non-fixture site receipts for HOST_I and HOST_A; distinct lease, attempt and independence-domain identities; direct anonymous HTTPS with no proxy, credential, repository mount, ambient trust store or retry; exact V20 recipe V6, command registry V5 and destination set with the frozen live-bootstrap commit and tree; frozen CA and Debian keyring bindings; one DNS resolution and only recipe-listed redirects, hosts, paths, queries, sizes, hashes and authentication objects"
        ),
        "freshness": "one unexpired single-attempt receipt and one capture generation per site; a failed authority generation consumes its receipt and recovery requires a successor plus fresh receipt; no retry or receipt replay",
        "profile_input": "TD-010F-A8-PRODUCT-CAPSULE-V9/V18/V19/V20 fd-only recipe V6, command-registry V5 and live-bootstrap VCS identity preimage",
        "receipt_binding": [
            "site_id", "independence_domain", "destination_set_sha256", "recipe_id",
            "command_registry_id", "network_policy", "credential_absence_proof",
            "repository_absence_proof", "single_dns_resolution",
        ],
        "invalidation": [
            "lease-expiry-or-replay", "site-or-independence-domain-alias", "recipe-registry-or-destination-drift",
            "dns-or-redirect-retry", "credential-repository-proxy-or-trust-policy-drift", "fixture-receipt",
            "descriptor-access-drift", "consumed-receipt-reuse",
        ],
    })


def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    return {
        "schema": SCOPED_SCHEMA, "product_task_count": 1, "bootstrap_task_count": 0,
        "unified_task_count": 1, "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v122", "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _invalidated_phases(nodes: list[dict[str, Any]], edges: list[dict[str, Any]], order: list[str]) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS: invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "NATIVE_SOURCE_CAPTURE_LIVE_BOOTSTRAP_IDENTITY_REPAIR_AUTHORITY_SUCCESSOR_V1", "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID, "source_phase_ids": list(SOURCE_PHASE_IDS), "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_LIVE_BOOTSTRAP_VCS_IDENTITY_INCOMPLETE",
        "observed_failure_codes": ["SEALED_INPUT_ACCESS_INVALID", "SOURCE_SIGNATURE_INVALID", "SOURCE_ARTIFACT_DIGEST_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": "54976a0f2d2672fa99467f667759116cdf43925ef00100fa987509f715bfbbdf",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_cas_state": "EMPTY",
        "failed_attempt_receipt_state": "ALL_FOUR_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": ["docs/release/v1_0/native-bootstrap-source-lock.v2.json", INTEL_OUTPUT, AMD_OUTPUT],
        "decision_successor_path": SUCCESSOR_PATH, "predecessor_source_commit": V121_SOURCE_COMMIT,
        "predecessor_authority_sha256": V121_POINTER_SHA256, "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(), "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "V20_RECIPE_V6_REGISTRY_V5_DESTINATION_SET_AND_OUTPUT_ROOTS",
        "producer_change": "ACCEPT_EXACT_TAG_FREE_DIRECT_COMMIT_VCS_IDENTITY",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "V20_VCS_IDENTITY_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED_AFTER_FAILED_AUTHORITY_GENERATION",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": ["live_bootstrap_peeled_commit", "live_bootstrap_tree", "direct_commit_vcs_shape", "recipe_registry_destination_identity", "source_capture_output_roots", "failed_attempt_evidence", "consumed_receipt_recovery", "native_authority", "v1_000a_evidence_requirements", "transition_waiting_external_capability"],
        "repair_row_count": len(REPAIR_ROWS), "repair_row_set_sha256": REPAIR_ROWS_SHA256,
        "waiting_external_capability_ids": [CAPABILITY_ID], "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True, "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False, "invalidated_phase_ids": invalidated, "invalidated_phase_count": len(invalidated),
    }


def _validate_source_semantics(root: Path) -> None:
    expected = {
        "docs/architecture/native_toolchain_capsule_v2.md": "bd485101c9673a6229ece2d5ab0fedacdd0d49406639996b65b5b5f6248c1321",
        NATIVE_AUTHORITY_PATH: NATIVE_AUTHORITY_SHA256,
        RECIPE_PATH: RECIPE_SHA256,
        REGISTRY_PATH: REGISTRY_SHA256,
        V119_FAILURE_PATH: "06c4d949ef30ab7f73b748f416ba881af005469715a9581cec11e55afb010b95",
        V120_FAILURE_PATH: "c42ba0bdb1e4e7e17c55213688f7eea3cdff3314f4676a69c17f18d064daab31",
        V121_FAILURE_PATH: "57a3a567d243c8aa79544e7754d401783ce35b7a54da2655b734be9a6f109221",
        REDIRECT_DIAGNOSTIC_PATH: "2c884c6cc3cba579dea56efaf200ce43d8a03d15b66cac5edd5505db2dc7cc2a",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem": "d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
    }
    for path, digest in expected.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V122 frozen capture source drift: {path}")
    runner = (root / RUNNER_PATH).read_text()
    for fragment in ("DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "native-bootstrap-recipe.v6.json", RECIPE_SHA256, REGISTRY_ID, DESTINATION_SET_SHA256, INTEL_OUTPUT, AMD_OUTPUT, "--recipe-fd=3", "--response-set-fd=8", "--intel-receipt-fd=3", "--receipt-fd=11", "SOURCE_CAPTURE_SITES_NOT_INDEPENDENT", "syscall.O_RDONLY|syscall.O_CLOEXEC", "newWriteOnlyOutput"):
        if fragment not in runner: raise ValidationFailure(f"V122 launcher semantics drift: {fragment}")
    producer = (root / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
    producer_test = (root / "tools/cmd/capture-native-bootstrap-sources/main_test.go").read_text()
    for fragment in (
        "normalizeSourceArchiveStage(source, digest, &stage)",
        "if digest == source.expectedSHA256",
        'stage.kind = "SOURCE_ARCHIVE"',
        "directCommitComplete",
        'authentication_mode") == "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS"',
        "contract.ValidateExecutableRecipeV6",
    ):
        if fragment not in producer: raise ValidationFailure(f"V122 producer stage-role repair drift: {fragment}")
    if "TestNormalizeSourceAuthenticationObjectAsSourceArchive" not in producer_test or "unrelated stage kind" not in producer_test or "TestParseActiveCurrentNativeV20Recipe" not in producer_test or "mismatched direct-commit identity" not in producer_test:
        raise ValidationFailure("V122 producer regression test drift")
    v118_failure = json.loads((root / V118_FAILURE_PATH).read_bytes())
    if v118_failure.get("attempt_id") != CONSUMED_ATTEMPT_IDS[0] or v118_failure.get("failure_class") != "SEALED_INPUT_ACCESS_INVALID" or v118_failure.get("network_capture_started") is not False:
        raise ValidationFailure("V122 V118 failed attempt evidence drift")
    v119_failure = json.loads((root / V119_FAILURE_PATH).read_bytes())
    if v119_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[1] or v119_failure.get("capture_attempt_id") != "ed42baee6dca3d916dff6d8d43598bd75aff2cbf5ba79e4e28af6463cbbda78a" or v119_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v119_failure.get("failure_message") != "unlisted redirect" or v119_failure.get("network_capture_started") is not True or v119_failure.get("receipt_consumed") is not True or v119_failure.get("retry_performed") is not False or v119_failure.get("http_response_set_bytes") != 0 or v119_failure.get("cas_regular_file_count") != 0:
        raise ValidationFailure("V122 V119 failed attempt evidence drift")
    v120_failure = json.loads((root / V120_FAILURE_PATH).read_bytes())
    if v120_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[2] or v120_failure.get("capture_attempt_id") != "4d43d1dec1bb1522c6b53a1cd29538325b974b6a22fd2098454a043fedaf13f8" or v120_failure.get("failure_class") != "SOURCE_ARTIFACT_DIGEST_MISMATCH" or v120_failure.get("failure_message") != "source archive stage identity mismatch" or v120_failure.get("network_capture_started") is not True or v120_failure.get("receipt_consumed") is not True or v120_failure.get("retry_performed") is not False or v120_failure.get("http_response_set_bytes") != 0 or v120_failure.get("cas_regular_file_count") != 0 or v120_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V122 V120 failed attempt evidence drift")
    v121_failure = json.loads((root / V121_FAILURE_PATH).read_bytes())
    if v121_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[3] or v121_failure.get("capture_attempt_id") != "54976a0f2d2672fa99467f667759116cdf43925ef00100fa987509f715bfbbdf" or v121_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v121_failure.get("failure_message") != "WebPKI VCS identity missing: peeled_commit" or v121_failure.get("network_capture_started") is not True or v121_failure.get("receipt_consumed") is not True or v121_failure.get("retry_performed") is not False or v121_failure.get("http_response_set_bytes") != 0 or v121_failure.get("cas_regular_file_count") != 0 or v121_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V122 V121 failed attempt evidence drift")
    diagnostic = json.loads((root / REDIRECT_DIAGNOSTIC_PATH).read_bytes())
    if diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or diagnostic.get("qualification_evidence") is not False or diagnostic.get("redirects_followed") is not False or diagnostic.get("timestamp_state") != "NOT_RECORDED" or len(diagnostic.get("observations", [])) != 4:
        raise ValidationFailure("V122 redirect diagnostic drift")
    recipe = json.loads((root / RECIPE_PATH).read_bytes())
    registry = json.loads((root / REGISTRY_PATH).read_bytes())
    live = next(row for row in recipe.get("acquisition_plan", {}).get("literal_rows", []) if row.get("source_id") == "SL-LIVE-BOOTSTRAP-9A268C4C")
    if recipe.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V20" or recipe.get("recipe_id") != RECIPE_ID or recipe.get("command_registry", {}).get("registry_id") != REGISTRY_ID or registry.get("registry_id") != REGISTRY_ID or live.get("vcs_ref") != "9a268c4c39cae952b268bc86da342be2175f03d4" or live.get("peeled_commit") != "9a268c4c39cae952b268bc86da342be2175f03d4" or live.get("tree") != "a1cdd49e41776ce150b790fe18f93c7611a142ae":
        raise ValidationFailure("V122 recipe or command-registry identity drift")


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    generation = _replace(copy.deepcopy(load_v121_generation(root)))
    _set_generation_identity(generation); _repair_task_contract(generation); _repair_capability(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0: raise ValidationFailure("V122 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v124", "generation": "product-orchestration-v122",
        "phase_nodes": nodes, "phase_edges": edges, "phase_topological_order": order,
        "phase_node_count": len(nodes), "phase_edge_count": len(edges), "phase_cycle_count": 0,
        "authority_successor_invalidation": _successor_invalidation(root, invalidated),
    }
    transition = copy.deepcopy(generation["transition_policy"])
    transition.update({
        "authority_repair_owner_task_id": "V1-100", "authority_repair_ready_phase_id": NEXT_READY_PHASE,
        "authority_repair_root_phase_ids": list(SOURCE_PHASE_IDS), "authority_repair_waiting_external_capability_ids": [CAPABILITY_ID],
        "authority_repair_consumed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "authority_repair_fresh_receipt_required": True,
        "predecessor_authority_sha256": V121_POINTER_SHA256, "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V122_GENERATION_CACHE, _V122_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V122_GENERATION_CACHE is None or _V122_GENERATION_ROOT != root:
        _V122_GENERATION_CACHE, _V122_GENERATION_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V122_GENERATION_CACHE)


def load_generation(root: Path) -> dict[str, Any]:
    manifest = json.loads((root / ACTIVE_POINTER).read_bytes())
    return {
        "generation": manifest["generation"], "task_graph": json.loads((root / OUTPUT_ORDER[0]).read_bytes()),
        "task_io": json.loads((root / OUTPUT_ORDER[1]).read_bytes()), "capabilities": json.loads((root / OUTPUT_ORDER[2]).read_bytes()),
        "evidence": json.loads((root / OUTPUT_ORDER[3]).read_bytes()), "proof_modules": json.loads((root / OUTPUT_ORDER[4]).read_bytes()),
        "proof_cases": json.loads((root / OUTPUT_ORDER[5]).read_bytes()), "invalidation": json.loads((root / OUTPUT_ORDER[6]).read_bytes()),
        "coverage": json.loads((root / OUTPUT_ORDER[7]).read_bytes()), "local_output_catalog": json.loads((root / OUTPUT_ORDER[8]).read_bytes()),
        "scoped_proof_cases": json.loads((root / SCOPED_PROOF_CASES_PATH).read_bytes()), "native_authority": manifest["native_authority"],
        "transition_policy": manifest["transition_policy"], "promotion_policy": manifest["promotion_policy"],
    }


def _validate_repair(root: Path, generation: dict[str, Any]) -> None:
    task = _io_task(generation["task_io"]); commands = {row["id"]: row for row in task["commands"]}
    for command_id, argv in {"V1-000A.tdd.0": TDD_0, "V1-000A.tdd.1": TDD_1, "V1-000A.tdd.2": TDD_2, "V1-000A.tdd.3": TDD_3}.items():
        if commands[command_id]["argv"] != argv: raise ValidationFailure(f"V122 {command_id} repair drift")
    if commands["V1-000A.tdd.1"]["environment_refs"] != ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"] or commands["V1-000A.tdd.2"]["environment_refs"] != ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"] or commands["V1-000A.tdd.3"]["environment_refs"]:
        raise ValidationFailure("V122 capture environment binding drift")
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != FOCUSED or "any consumed HOST_I receipt" not in detail["forbidden"] or "V9/V18/V19/V20" not in detail["done"]:
        raise ValidationFailure("V122 V1-000A task detail drift")
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if capability["kind"] != "two-site-fd-only-literal-source-capture" or "no proxy" not in capability["dispatch_requirement"] or capability["receipt_binding"] != ["site_id", "independence_domain", "destination_set_sha256", "recipe_id", "command_registry_id", "network_policy", "credential_absence_proof", "repository_absence_proof", "single_dns_resolution"]:
        raise ValidationFailure("V122 source-capture capability repair drift")
    transition = generation["transition_policy"]
    if transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE or transition.get("authority_repair_root_phase_ids") != list(SOURCE_PHASE_IDS) or transition.get("authority_repair_waiting_external_capability_ids") != [CAPABILITY_ID] or transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS or transition.get("authority_repair_fresh_receipt_required") is not True:
        raise ValidationFailure("V122 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues: raise ValidationFailure("V122 selector identity mismatch: " + ", ".join(selector_issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches: raise ValidationFailure("V122 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation); _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]: raise ValidationFailure(f"V122 {key} digest closure drift")
    predecessor = load_v121_generation(ROOT)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V122 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v121_snapshot(root)
    if generation.get("generation") != "product-orchestration-v122": raise ValidationFailure("V122 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v122", "task_io": "tetra.v1.roadmap.task-io.v122",
        "capabilities": "tetra.v1.external-capabilities.v121", "evidence": "tetra.v1.roadmap.evidence-contracts.v121",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v122", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v122", "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v121",
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema or generation[key].get("generation") != "product-orchestration-v122":
            raise ValidationFailure(f"V122 {key} identity mismatch")
    _validate_repair(root, generation); _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"]); invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if invalidation.get("schema") != "tetra.v1.invalidation-graph.v124" or invalidation.get("phase_nodes") != nodes or invalidation.get("phase_edges") != edges or invalidation.get("phase_topological_order") != order or invalidation.get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V122 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    if scoped.get("schema") != SCOPED_SCHEMA or scoped.get("generation") != "product-orchestration-v122" or scoped.get("task_case_manifests") != [scoped_manifest]:
        raise ValidationFailure("V122 scoped proof registry drift")
    if generation != _build_generation(root): raise ValidationFailure("V122 generation differs from exact successor")


def readiness_report(root: Path, generation: dict[str, Any]) -> dict[str, Any]:
    validate_generation(root, generation)
    invalidated = generation["invalidation"]["authority_successor_invalidation"]["invalidated_phase_ids"]
    return {
        "ready_phase_count": 0, "next_ready_phase": NEXT_READY_PHASE, "repository_local_phase_ids": [],
        "waiting_external_capability_ids": [CAPABILITY_ID], "proof_ref_mismatch_count": 0,
        "selector_identity_mismatch_count": 0, "expanded_proof_case_count": generation["proof_cases"]["expanded_case_count"],
        "repair_row_count": len(REPAIR_ROWS), "invalidated_phase_count": len(invalidated), "authority_repair_owner_task_id": "V1-100",
        "source_binding_count": len(SOURCE_PATHS), "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
        "external_publication_authorized": False,
    }


def _appendix() -> str:
    return (
        "# Tetra v1 Product Orchestration V122 native source capture live-bootstrap identity repair\n\n"
        "V122 preserves immutable V121 and all four consumed HOST_I attempts.\n"
        "Native V20 binds the frozen live-bootstrap commit and tree through recipe V6,\n"
        "command registry V5, and the successor destination set.\n"
        "A fresh external HOST_I receipt is mandatory.\n"
        "Two real current non-fixture site receipts with distinct independence identities remain mandatory.\n"
        "V1-000A evidence waits for that external capability.\nNo external publication is authorized.\n"
    )


def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root); validate_generation(root, generation); values: dict[str, bytes] = {}
    keys = ("task_graph", "task_io", "capabilities", "evidence", "proof_modules", "proof_cases", "invalidation", "coverage", "local_output_catalog")
    for index, key in enumerate(keys): values[OUTPUT_ORDER[index]] = _json_bytes(generation[key], canonical=True)
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v122", "generation": "product-orchestration-v122", "active_pointer": ACTIVE_POINTER,
        "entries": [{"path": path, "kind": "FILE", "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"} for path in registry_paths],
    }, canonical=True)
    output_rows = [{"task_id": row["task_id"], "locator": row["locator"], "availability_phase": row["availability_phase"], "owner": row["task_id"]} for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({"schema": "tetra.v1.roadmap.output-content-registry.v121", "generation": "product-orchestration-v122", "rows": output_rows, "row_count": len(output_rows)}, canonical=True)
    values[OUTPUT_ORDER[12]] = _appendix().encode(); values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"], canonical=True)
    source_rows = [{"path": path, "bytes_u64": str((root / path).stat().st_size), "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest()} for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({"schema": "tetra.v1.roadmap.generation-closure.v120", "generation": "product-orchestration-v122", "members": closure_members, "member_count": len(closure_members), "source_rows": source_rows, "source_row_count": len(source_rows)}, canonical=True)
    content_rows = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(b"tetra-product-orchestration-v122\0" + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v122", "manifest_version": 122, "generation": "product-orchestration-v122", "active": True,
        "predecessor": {"path": V121_POINTER, "sha256": V121_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
        "native_authority": generation["native_authority"], "content_rows": content_rows, "content_row_count": len(content_rows),
        "source_rows": source_rows, "source_row_count": len(source_rows), "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST", "transition_policy": generation["transition_policy"], "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER: raise ValidationFailure("partial or reordered V122 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]: continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True): raise ValidationFailure(f"noncanonical V122 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {"path": path, "bytes_u64": str(len(outputs[path])), "sha256": hashlib.sha256(outputs[path]).hexdigest()}:
            raise ValidationFailure(f"mixed or stale V122 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {"path": path, "bytes_u64": str(len(payload)), "sha256": hashlib.sha256(payload).hexdigest()}:
            raise ValidationFailure(f"V122 renderer source binding drift: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True); outputs = _render_outputs(root); _validate_output_bytes(root, outputs)
    output_count = len(outputs); generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("authoritative V122 successor differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists(): raise ValidationFailure("pending V122 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v122-stage-", dir=root)); backups = stage / "backups"; backups.mkdir(); published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path; target.parent.mkdir(parents=True, exist_ok=True); target.write_bytes(data)
        journal.write_bytes(_json_bytes({"schema": "tetra.v1.product-orchestration-transaction.v1", "state": "PREPARED", "output_order": list(OUTPUT_ORDER), "active_pointer": ACTIVE_POINTER}, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists(): shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True); os.replace(stage / "outputs" / path, destination); published.append(path)
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("published V122 member differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation); journal.unlink()
        return {"mode": "write", "status": "published", "output_count": output_count, "generation_sha256": generation_sha256}
    except BaseException:
        for path in reversed(published):
            index = OUTPUT_ORDER.index(path); destination = root / path; backup = backups / str(index)
            if backup.exists(): os.replace(backup, destination)
            elif destination.exists(): destination.unlink()
        if journal.exists(): journal.unlink()
        raise
    finally: shutil.rmtree(stage, ignore_errors=True)


def main(arguments: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description="Product Orchestration V122 live-bootstrap identity repair renderer")
    modes = parser.add_mutually_exclusive_group(); modes.add_argument("--check", action="store_true"); modes.add_argument("--write", action="store_true"); modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try: result = write_contract_sources(ROOT) if options.write_contracts else run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v122: {error}", file=os.sys.stderr); return 1
    print(json.dumps(result, sort_keys=True)); return 0


if __name__ == "__main__": raise SystemExit(main())
