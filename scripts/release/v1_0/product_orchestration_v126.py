#!/usr/bin/env python3
"""Render V126 with the GNU keyring identity repair authority."""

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
    """The V126 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V125_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v125.py"
V125_POINTER = "docs/contracts/release/v1-authority-manifest.v125.json"
V125_POINTER_SHA256 = "f8e3178f33fe610a32247eb47a010d0502e7af2795cb2800c0d8a51acc3ae7e2"
V125_SOURCE_COMMIT = "af4d72970c7d6f1f43aa7b7a39fb65a80d56951c"
SUCCESSOR_PATH = "docs/architecture/native_source_capture_gnu_keyring_identity_repair_authority_successor_v1.md"
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v24.md"
NATIVE_AUTHORITY_SHA256 = "8a08a4e72d8a232db62dfd482f3ac47ceed9a1ac1dc2d9bd4a913e21b283f708"
RUNNER_PATH = "tools/cmd/run-native-bootstrap-source-capture/main.go"
RUNNER_TEST_PATH = "tools/cmd/run-native-bootstrap-source-capture/main_test.go"
V118_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v16/failed-attempts/HOST_I-ATTEMPT-453023ed_failure.json"
V119_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v16/failed-attempts/HOST_I-V119-ed42baee-failure.json"
V120_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v18/failed-attempts/HOST_I-V120-4d43d1de-failure.json"
V121_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v18/failed-attempts/HOST_I-V121-54976a0f-failure.json"
V122_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v20/failed-attempts/HOST_I-V122-1779bb04-failure.json"
V123_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v21/failed-attempts/HOST_I-V123-3cc995ff-failure.json"
V124_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v22/failed-attempts/HOST_I-V124-d238272b-failure.json"
V125_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v23/failed-attempts/HOST_I-V125-89af4015-failure.json"
REDIRECT_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v18/diagnostics/debian-snapshot-redirects.v1.json"
GLIBC_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v21/diagnostics/glibc-smart-http-mirror-v124.v1.json"
GNU_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v23/diagnostics/gnu-keyring-mutation-v126.v1.json"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
PREDECESSOR_INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v23/source-intel"
PREDECESSOR_AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v23/source-amd"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v24/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v24/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v10.json"
RECIPE_SHA256 = "4feb957128cd8559f34dd4f0b278bacb73a02983e7e60fc0e4699a1aa89b77b2"
RECIPE_ID = "6e6da67d0e61e0510fb95ee4c45be4ff5a922b5280d3f98cfb6baa9d35e3df6c"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v9.json"
REGISTRY_SHA256 = "e6f0fc5a1492bd02481fdeb2cb6e9721d68f171f013bdb8900e34fe5e5f32304"
REGISTRY_ID = "a469f0118a80d585229b3bcf7dc294f69a06a6d041ea301cc1147d3c47195221"
DESTINATION_SET_SHA256 = "9144ea7f9d8249d80fd428eaa1feaa17b5e7e9584594d0adeb704088094019e9"
GNU_KEYRING_BYTES = 3687794
GNU_KEYRING_SHA256 = "b136fbe57ade4ee5270ca66c402cae7b50349fd07646b5b3de7962d58d4df608"
CONSUMED_ATTEMPT_IDS = [
    "HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e",
    "HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809",
    "HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f",
    "HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb",
    "HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9",
    "HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33",
    "HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f",
    "HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1",
]
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
TASK_ID = "V1-000A"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v126"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v126"


def _load_v125_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v125_for_v126", V125_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V125 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V125 = _load_v125_module()
_BASE = _V125._BASE
_PHASE_PROJECTION = _V125._PHASE_PROJECTION
_DESCENDANTS = _V125._DESCENDANTS
V125_OUTPUT_ORDER = _V125.OUTPUT_ORDER
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v126.json",
    "docs/contracts/release/v1-roadmap-task-io.v126.json",
    "docs/contracts/release/v1-external-capabilities.v125.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v125.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v126.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v126.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v128.json",
    "docs/contracts/release/v1-roadmap-coverage.v126.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v125.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v126.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v125.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v124.json",
    "docs/plans/2026-08-27-tetra-v1-product-orchestration-v126-native-source-capture-gnu-keyring-identity-repair-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v126.json",
    "docs/contracts/release/v1-authority-manifest.v126.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V125_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v125_native_source_capture_smart_http_response_drain_repair_authority_successor_test.py"
)
V126_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v126_native_source_capture_gnu_keyring_identity_repair_authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted((
    V125_POINTER,
    "scripts/release/v1_0/product_orchestration_v125.py",
    "scripts/release/v1_0/validate-v1-roadmap-v125.py",
    V125_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v126.py",
    "scripts/release/v1_0/validate-v1-roadmap-v126.py",
    V126_TEST_PATH,
    SUCCESSOR_PATH,
    "docs/architecture/native_source_capture_smart_http_response_drain_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_complete_glibc_mirror_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_glibc_mirror_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_live_bootstrap_identity_repair_authority_successor_v1.md",
    "docs/architecture/native_toolchain_capsule_v2.md",
    "docs/architecture/native_toolchain_capsule_v17.md",
    "docs/architecture/native_toolchain_capsule_v18.md",
    "docs/architecture/native_toolchain_capsule_v19.md",
    "docs/architecture/native_toolchain_capsule_v20.md",
    "docs/architecture/native_toolchain_capsule_v21.md",
    "docs/architecture/native_toolchain_capsule_v22.md",
    "docs/architecture/native_toolchain_capsule_v23.md",
    NATIVE_AUTHORITY_PATH,
    "docs/architecture/native_toolchain_capsule_v9.md",
    "docs/architecture/native_toolchain_capsule_v13.md",
    "docs/architecture/native_toolchain_capsule_v16.md",
    "docs/contracts/release/external-capability-receipt.v1.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v5.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v6.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v7.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v8.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v9.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v10.schema.json",
    "docs/contracts/release/native-command-source-registry.v4.schema.json",
    "docs/contracts/release/native-command-source-registry.v5.schema.json",
    "docs/contracts/release/native-command-source-registry.v6.schema.json",
    "docs/contracts/release/native-command-source-registry.v7.schema.json",
    "docs/contracts/release/native-command-source-registry.v8.schema.json",
    "docs/contracts/release/native-command-source-registry.v9.schema.json",
    "docs/release/v1_0/native-bootstrap-recipe.v5.json",
    "docs/release/v1_0/native-bootstrap-recipe.v6.json",
    "docs/release/v1_0/native-bootstrap-recipe.v7.json",
    "docs/release/v1_0/native-bootstrap-recipe.v8.json",
    "docs/release/v1_0/native-bootstrap-recipe.v9.json",
    "docs/release/v1_0/native-command-source-registry.v4.json",
    "docs/release/v1_0/native-command-source-registry.v5.json",
    "docs/release/v1_0/native-command-source-registry.v6.json",
    "docs/release/v1_0/native-command-source-registry.v7.json",
    RECIPE_PATH,
    REGISTRY_PATH,
    "scripts/release/v1_0/native_toolchain_v18_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v20_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v21_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v22_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v23_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v24_source_capture.py",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/scriptstest/release_v10/native_toolchain_v18_source_capture_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v19_source_stage_role_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v20_live_bootstrap_identity_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v21_glibc_mirror_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v22_glibc_complete_mirror_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v23_response_drain_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v24_gnu_keyring_successor_test.py",
    "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    "tools/cmd/capture-native-bootstrap-sources/main.go",
    "tools/cmd/capture-native-bootstrap-sources/main_test.go",
    "tools/cmd/capture-native-bootstrap-sources/derivation_test.go",
    "tools/cmd/capture-native-bootstrap-sources/gitcapture.go",
    "tools/cmd/capture-native-bootstrap-sources/gitcapture_test.go",
    "tools/cmd/verify-native-bootstrap-capture/main.go",
    "tools/cmd/verify-native-bootstrap-capture/main_test.go",
    RUNNER_PATH,
    RUNNER_TEST_PATH,
    V118_FAILURE_PATH,
    V119_FAILURE_PATH,
    V120_FAILURE_PATH,
    V121_FAILURE_PATH,
    V122_FAILURE_PATH,
    V123_FAILURE_PATH,
    V124_FAILURE_PATH,
    V125_FAILURE_PATH,
    REDIRECT_DIAGNOSTIC_PATH,
    GLIBC_DIAGNOSTIC_PATH,
    GNU_DIAGNOSTIC_PATH,
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/plan_algorithms.go",
    "tools/internal/nativebootstrapverify/plan_replay.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
)))
_PATH_REPLACEMENTS = dict(zip(V125_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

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

REPAIR_ROWS_SHA256 = "ad2aceff1ab05c3f3da9f3ecdd823c1dcd71dcf7055fe1650529049383765198"
SOURCE_PATH_SET_SHA256 = "a2aaba2ba79aa8a68c464ca7a7bb36cf9d673eba436c3e4244f99a5c68d26ee0"
JOURNAL = ".product-orchestration-v126-transaction.json"
_V125_GENERATION_CACHE: dict[str, Any] | None = None
_V125_GENERATION_ROOT: Path | None = None
_V126_GENERATION_CACHE: dict[str, Any] | None = None
_V126_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V125._json_bytes(value, canonical=canonical)


def _matches_output(path: Path, expected: bytes) -> bool:
    return path.is_file() and path.read_bytes() == expected


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=True).encode()).hexdigest()


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows = (
        (TASK_ID, "gnu_keyring_identity", "BYTES_3675217_SHA256_5DE4E5FC", "BYTES_3687794_SHA256_B136FBE5"),
        (TASK_ID, "recipe_registry_destination", "V23_RECIPE_V9_REGISTRY_V8", "V24_RECIPE_V10_REGISTRY_V9"),
        (TASK_ID, "capture_consumer_schema_role", "RECIPE_V9", "RECIPE_V10"),
        (TASK_ID, "output_roots", "NATIVE_TOOLCHAIN_V23", "NATIVE_TOOLCHAIN_V24"),
        (TASK_ID, "failed_attempt", "V118_V119_V120_V121_V122_V123_V124", "V118_V119_V120_V121_V122_V123_V124_V125_PRESERVED"),
        (TASK_ID, "latest_failure", "SOURCE_SIGNATURE_INVALID_RESPONSE_BODY_NOT_FULLY_CONSUMED", "SOURCE_ARTIFACT_SIZE_MISMATCH_GNU_KEYRING_MUTATION"),
        (TASK_ID, "failed_attempt_receipt", "SEVEN_CONSUMED", "EIGHT_CONSUMED_AND_FORBIDDEN"),
        (TASK_ID, "recovery_authority", "V125_RETRY", "V126_FRESH_RECEIPT_GENERATION"),
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()


def _repair_rows_digest() -> str:
    return hashlib.sha256("".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()).hexdigest()


def _path_set_digest() -> str:
    return hashlib.sha256("".join(path + "\n" for path in SOURCE_PATHS).encode()).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v126-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode()); digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V126 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if not path or "\\" in path or pure.is_absolute() or ".." in pure.parts or str(pure) != path or not (root / path).is_file():
            raise ValidationFailure(f"V126 source path is invalid: {path}")


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-gnu-keyring-identity-repair-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-GNU-KEYRING-IDENTITY-REPAIR-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR", "owner=V1-100",
        f"predecessor_manifest={V125_POINTER}", f"predecessor_sha256={V125_POINTER_SHA256}",
        f"predecessor_source_commit={V125_SOURCE_COMMIT}", f"root_phase={SOURCE_PHASE_ID}",
        f"next_ready_phase={NEXT_READY_PHASE}", "readiness=WAITING_EXTERNAL_CAPABILITY",
        f"capability={CAPABILITY_ID}", "site_count=2", "site_profiles=HOST_I,HOST_A",
        "capture_argv_profile=FD_3_4_5_TO_6_7_8", "verify_argv_profile=FD_3_THROUGH_11",
        "network_policy=DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "fixture_receipts=FORBIDDEN",
        "input_descriptor_access=SEALED_READ_ONLY_REOPEN",
        "output_descriptor_access=NEW_WRITE_ONLY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt=89af4015113144e0d3e59c965b4fe3f1276de783d945e614f664cfa88a9319e4",
        "latest_failed_attempt_failure=SOURCE_ARTIFACT_SIZE_MISMATCH:GNU_KEYRING_MUTATED",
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
        f"repair_diagnostic={GNU_DIAGNOSTIC_PATH}",
        "repair_diagnostic_sha256=cc3d39e9a29ffc5443fa2944c1439fbba6d29304d3969ba732fa0b005ae05579",
        "repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY",
        "gnu_keyring_origin=https://ftp.gnu.org", "gnu_keyring_path=/gnu/gnu-keyring.gpg",
        "gnu_keyring_bytes=3687794", f"gnu_keyring_sha256={GNU_KEYRING_SHA256}",
        "gnu_keyring_mutability=FAIL_CLOSED_EXACT_IDENTITY_NO_SERVER_IMMUTABILITY_CLAIM",
        "glibc_smart_http_repository=https://gitlab.com/x86-glibc/glibc.git",
        "glibc_tag_object=5d3654a1b7dccb7959df975ab26868612dbcd24e",
        "glibc_commit=1c9988e52540c844928c6d93ff45305adc2c24a0",
        "glibc_tree=0fa358553eb3ed41bbebeea5ea153b53b63b75d3",
        "glibc_archive_sha256=59cbf8ee4222ab5e0f87fe1cc27852cd881e05ac22c535c9c566bca899aa6870",
        "smart_http_close_policy=BOUNDED_DRAIN_THROUGH_HASHING_OBSERVER_THEN_CLOSE_V1",
        "smart_http_response_limit_bytes=68719476736",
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
        "# Native source capture GNU keyring identity repair authority successor\n\n"
        "V126 preserves immutable V125 and all eight consumed HOST_I attempts.\n"
        "The V125 HOST_I attempt reached the network once. The producer rejected the mutable GNU\n"
        "keyring because its current byte count differed from recipe V9. Its response set and CAS\n"
        "stayed empty. The receipt is consumed and no retry is permitted.\n"
        "V126 selects Native V24. Recipe V10 preserves every V23 source archive, signature,\n"
        "derivation, and transport identity. It rebinds only the five shared GNU keyring objects\n"
        "to the exact observed 3,687,794 bytes and SHA-256. Command registry V9 moves only capture\n"
        "and pair verification to the V10 schema role.\n"
        "The GNU server path remains mutable. The exact byte count and digest make further mutation\n"
        "fail closed; they do not claim server-side immutability.\n"
        "The destination set and output roots advance with the new authority identities.\n"
        "A fresh external receipt is mandatory for the corrected HOST_I generation.\n"
        "The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,\n"
        "ambient trust store, or retry.\n"
        "The two site receipts must bind distinct lease, attempt, and independence-domain identities.\n"
        "V1-000A evidence is the invalidation root and waits for the two external site receipts.\n"
        "No fixture is promotion evidence.\nNo external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_GNU_KEYRING_IDENTITY_REPAIR_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_GNU_KEYRING_IDENTITY_REPAIR_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_NATIVE_SOURCE_CAPTURE_GNU_KEYRING_IDENTITY_REPAIR_ROWS_V1 -->\n```text\n"
        + _repair_rows_projection()
        + "```\n<!-- END TETRA_V1_NATIVE_SOURCE_CAPTURE_GNU_KEYRING_IDENTITY_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256 or _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V126 frozen source or repair digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V126 decision bytes differ from renderer")


def validate_v125_snapshot(root: Path) -> None:
    global _V125_GENERATION_CACHE, _V125_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V125_POINTER).read_bytes()).hexdigest() != V125_POINTER_SHA256:
        raise ValidationFailure("immutable Product V125 predecessor drift")
    if _V125_GENERATION_CACHE is None or _V125_GENERATION_ROOT != root:
        generation = _V125.load_generation(root)
        _V125_GENERATION_CACHE, _V125_GENERATION_ROOT = generation, root


def load_v125_generation(root: Path) -> dict[str, Any]:
    validate_v125_snapshot(root)
    if _V125_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V125 predecessor is absent")
    return copy.deepcopy(_V125_GENERATION_CACHE)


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
        ("product-orchestration-v125", "product-orchestration-v126"),
        ("tetra.v1.roadmap.task-graph.v125", "tetra.v1.roadmap.task-graph.v126"),
        ("tetra.v1.roadmap.task-io.v125", "tetra.v1.roadmap.task-io.v126"),
        ("tetra.v1.external-capabilities.v124", "tetra.v1.external-capabilities.v125"),
        ("tetra.v1.roadmap.evidence-contracts.v124", "tetra.v1.roadmap.evidence-contracts.v125"),
        ("tetra.v1.roadmap.proof-registry.v125", "tetra.v1.roadmap.proof-registry.v126"),
        ("tetra.v1.roadmap.proof-case-manifest.v125", "tetra.v1.roadmap.proof-case-manifest.v126"),
        ("tetra.v1.roadmap.proof-cases.v125", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v127", "tetra.v1.invalidation-graph.v128"),
        ("tetra.v1.roadmap.coverage.v125", "tetra.v1.roadmap.coverage.v126"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v124", "tetra.v1.roadmap.local-output-contract-catalog.v125"),
        ("tetra.v1.roadmap-authority-registry.v125", "tetra.v1.roadmap-authority-registry.v126"),
        ("tetra.v1.roadmap.output-content-registry.v124", "tetra.v1.roadmap.output-content-registry.v125"),
        ("tetra.v1.roadmap.generation-closure.v123", "tetra.v1.roadmap.generation-closure.v124"),
        ("tetra.v1.authority-manifest.v125", "tetra.v1.authority-manifest.v126"),
    ): value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v126"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V24",
        "integration_state": "ACTIVE_GNU_KEYRING_IDENTITY_REPAIR",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v126", "task_io": "tetra.v1.roadmap.task-io.v126",
        "capabilities": "tetra.v1.external-capabilities.v125", "evidence": "tetra.v1.roadmap.evidence-contracts.v125",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v126", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v126",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v125",
    }
    for key, schema in schemas.items(): generation[key].update({"schema": schema, "generation": "product-orchestration-v126"})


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
        if command["argv"] != old: raise ValidationFailure(f"V126 predecessor {command_id} drift")
        command["argv"], command["environment_refs"] = copy.deepcopy(new), environment
    task["evidence_requirements"] = [
        "The HOST_I V24-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The HOST_A V24-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The two capability receipts have distinct lease, attempt and independence-domain identities and bind recipe V10, command registry V9, the exact V24 destination set, no-proxy network policy and credential/repository absence proofs.",
        "The eight preserved HOST_I failures include the V125 GNU keyring size mismatch; every receipt is permanently consumed and no same-generation retry occurred.",
        "The receipt-free GNU keyring diagnostic remains repair input only and is not qualification or promotion evidence.",
        "Recipe V10 preserves every V23 source archive, signature, derivation rule and transport locator while rebinding only the five shared GNU keyring authentication objects to 3,687,794 bytes and the exact pinned SHA-256.",
        "Command registry V9 advances only capture and pair-verification recipe schema roles from V9 to V10 and preserves all other executable rows.",
        "The smart-HTTP observer drains the unread suffix through the same byte counter and SHA-256 under the 64 GiB limit before close, and it still rejects a read error, oversized body or absent EOF.",
        "The launcher passes sealed recipe, CA and keyring inputs through read-only descriptors and creates every regular producer and verifier output through a new write-only descriptor.",
        "The independent fd3-through-fd11 verifier publishes the exact final source lock and pair-validation artifacts only after both candidate locks and CAS roots agree.",
        "No consumed receipt, same-generation retry, fixture, legacy path grammar, proxy, credential, repository mount, ambient trust root, second DNS resolution or retry is promotion evidence.",
    ]
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != OLD_FOCUSED or "manifest-bound launcher" not in detail["implement"][2]:
        raise ValidationFailure("V126 predecessor V1-000A authored route drift")
    detail["focused"] = copy.deepcopy(FOCUSED)
    for path in (
        RUNNER_PATH, RUNNER_TEST_PATH, V119_FAILURE_PATH, V120_FAILURE_PATH,
        V121_FAILURE_PATH, V122_FAILURE_PATH, V123_FAILURE_PATH, V124_FAILURE_PATH,
        V125_FAILURE_PATH, REDIRECT_DIAGNOSTIC_PATH, GLIBC_DIAGNOSTIC_PATH,
        GNU_DIAGNOSTIC_PATH,
        NATIVE_AUTHORITY_PATH, RECIPE_PATH, REGISTRY_PATH,
        "scripts/release/v1_0/native_toolchain_v24_source_capture.py",
        "tools/scriptstest/release_v10/native_toolchain_v24_gnu_keyring_successor_test.py",
        "tools/cmd/capture-native-bootstrap-sources/main.go",
        "tools/cmd/capture-native-bootstrap-sources/main_test.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture_test.go",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    ):
        marker = "G:" + path
        if marker not in detail["files"]: detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume only WK-EXE-06's authenticated BootstrapTrustBundleV2, the exact V24 recipe V10, command registry V9 and destination set, and the Native V24 GNU keyring identity authority. "
        "Acquire two real current CAP-NATIVE-SOURCE-CAPTURE-V1 receipts for HOST_I and HOST_A with distinct lease, attempt and independence-domain identities. "
        "Use direct anonymous HTTPS with no proxy. Require the exact 3,687,794-byte GNU keyring and its pinned SHA-256 for GCC, Binutils, GMP, MPFR and MPC. Preserve every V23 source archive, signature, derivation and transport identity. Fetch glibc only from the preserved GitLab smart-HTTP mirror path and require the exact frozen tag object, tag target, commit, tree, commit time, normalized archive byte count, and SHA-256. Drain each unread smart-HTTP response suffix through the hashing observer under the exact aggregate byte limit before close. When an authenticated object's verified digest equals its source row's exact digest, classify the staged object as SOURCE_ARCHIVE before digest deduplication; retain every unrelated object role. The manifest-bound launcher verifies the receipts and frozen CA/keyring bytes, reopens sealed recipe/CA/keyring fds 3/4/5 read-only, passes the empty CAS directory on fd 6, and creates the receipt/response outputs on write-only fds 7/8. "
        "After both site trees exist, invoke the independent verifier with exact input fds 3 through 7 and output fds 8 through 11. Publish the final source lock only after candidate-lock and CAS equality succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or pass a producer or verifier input read-write or output read-write. Do not change recipe V10 or registry V9, accept a different GNU keyring size or digest, claim that its server path is immutable, use the V20 Sourceware locator or V21 incomplete bminor mirror, split glibc objects across transports, infer a VCS identity from the network, accept a different tag, commit, tree, archive size or digest, bypass the smart-HTTP response observer, ignore a drain error or byte-limit breach, normalize a stage whose verified digest differs from the source row, use an unlisted redirect, uncompressed Debian index path, legacy path-based capture grammar, fixture receipt, proxy, credential helper, repository mount, ambient trust store, mutable ref, second DNS lookup, inferred URL, retry, package script, shell extractor or compiler-produced source byte. "
        "Do not accept producer PASS text or publish externally."
    )
    detail["done"] = (
        "Both real independent site trees bind exact V9/V18/V19/V20/V21/V22/V23/V24 fd-only capture objects, recipe V10, command registry V9, capability receipts, read-only sealed inputs, new write-only outputs and immutable CAS roots. "
        "The independent pair verifier publishes one source lock only after full semantic agreement. Every negative remains fail-closed."
    )


def _repair_capability(generation: dict[str, Any]) -> None:
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if "no proxy" not in capability["dispatch_requirement"] or capability["kind"] != "two-site-fd-only-literal-source-capture":
        raise ValidationFailure("V126 predecessor source-capture capability drift")
    capability.update({
        "kind": "two-site-fd-only-literal-source-capture",
        "dispatch_requirement": (
            "exactly two real current non-fixture site receipts for HOST_I and HOST_A; distinct lease, attempt and independence-domain identities; direct anonymous HTTPS with no proxy, credential, repository mount, ambient trust store or retry; exact V24 recipe V10, command registry V9 and destination set with the pinned 3,687,794-byte GNU keyring SHA-256 and frozen glibc tag, commit, tree and normalized archive identity; bounded smart-HTTP response drain through the hashing observer before close; frozen CA and Debian keyring bindings; one DNS resolution and only recipe-listed redirects, hosts, paths, queries, sizes, hashes and authentication objects"
        ),
        "freshness": "one unexpired single-attempt receipt and one capture generation per site; a failed authority generation consumes its receipt and recovery requires a successor plus fresh receipt; no retry or receipt replay",
        "profile_input": "TD-010F-A8-PRODUCT-CAPSULE-V9/V18/V19/V20/V21/V22/V23/V24 fd-only recipe V10, command-registry V9, GNU keyring and smart-HTTP response-drain identity preimage",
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
        "generation": "product-orchestration-v126", "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _invalidated_phases(nodes: list[dict[str, Any]], edges: list[dict[str, Any]], order: list[str]) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS: invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "NATIVE_SOURCE_CAPTURE_GNU_KEYRING_IDENTITY_REPAIR_AUTHORITY_SUCCESSOR_V1", "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID, "source_phase_ids": list(SOURCE_PHASE_IDS), "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_MUTABLE_GNU_KEYRING_SIZE_IDENTITY_DRIFT",
        "observed_failure_codes": ["SEALED_INPUT_ACCESS_INVALID", "SOURCE_SIGNATURE_INVALID", "SOURCE_ARTIFACT_SIZE_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": "89af4015113144e0d3e59c965b4fe3f1276de783d945e614f664cfa88a9319e4",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_cas_state": "EMPTY",
        "failed_attempt_receipt_state": "ALL_EIGHT_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": ["docs/release/v1_0/native-bootstrap-source-lock.v2.json", INTEL_OUTPUT, AMD_OUTPUT],
        "decision_successor_path": SUCCESSOR_PATH, "predecessor_source_commit": V125_SOURCE_COMMIT,
        "predecessor_authority_sha256": V125_POINTER_SHA256, "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(), "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "V24_RECIPE_V10_REGISTRY_V9_DESTINATION_SET_AND_OUTPUT_ROOTS",
        "producer_change": "GNU_KEYRING_EXACT_BYTE_AND_DIGEST_IDENTITY_REBIND",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "V24_GNU_KEYRING_IDENTITY_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED_AFTER_FAILED_AUTHORITY_GENERATION",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": ["gnu_keyring_bytes", "gnu_keyring_sha256", "authentication_object_identities", "source_row_identities", "recipe_registry_destination_identity", "source_capture_output_roots", "failed_attempt_evidence", "consumed_receipt_recovery", "native_authority", "v1_000a_evidence_requirements", "transition_waiting_external_capability"],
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
        V122_FAILURE_PATH: "e52c875a841d3d206e5654ff956e9ce707d66073cd512442f3f7a0a8ec877b78",
        V123_FAILURE_PATH: "576a756ad48b3d52b99dc644348dfb8a53423188952bb94d9b12a3cf85841ae7",
        V124_FAILURE_PATH: "3c90a14b0366194afbc6dde0c91acd16548d1a5ce13c359a0e5a2dc4cbb9b416",
        V125_FAILURE_PATH: "d5b33c36872eddac2436526b8678d6ca1a204f35537f77598523b91e4b42f35c",
        REDIRECT_DIAGNOSTIC_PATH: "2c884c6cc3cba579dea56efaf200ce43d8a03d15b66cac5edd5505db2dc7cc2a",
        GLIBC_DIAGNOSTIC_PATH: "17fa99e32d2a4a254ea80794c7523914a201e317b61fac162cc0a97ec12e96d0",
        GNU_DIAGNOSTIC_PATH: "cc3d39e9a29ffc5443fa2944c1439fbba6d29304d3969ba732fa0b005ae05579",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem": "d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
    }
    for path, digest in expected.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V126 frozen capture source drift: {path}")
    runner = (root / RUNNER_PATH).read_text()
    for fragment in ("DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "native-bootstrap-recipe.v10.json", RECIPE_SHA256, REGISTRY_ID, DESTINATION_SET_SHA256, INTEL_OUTPUT, AMD_OUTPUT, "--recipe-fd=3", "--response-set-fd=8", "--intel-receipt-fd=3", "--receipt-fd=11", "SOURCE_CAPTURE_SITES_NOT_INDEPENDENT", "syscall.O_RDONLY|syscall.O_CLOEXEC", "newWriteOnlyOutput"):
        if fragment not in runner: raise ValidationFailure(f"V126 launcher semantics drift: {fragment}")
    producer = (root / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
    producer_test = (root / "tools/cmd/capture-native-bootstrap-sources/main_test.go").read_text()
    for fragment in (
        "normalizeSourceArchiveStage(source, digest, &stage)",
        "if digest == source.expectedSHA256",
        'stage.kind = "SOURCE_ARCHIVE"',
        "directCommitComplete",
        'authentication_mode") == "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS"',
        "contract.ValidateExecutableRecipeV10",
    ):
        if fragment not in producer: raise ValidationFailure(f"V126 producer stage-role repair drift: {fragment}")
    if "TestNormalizeSourceAuthenticationObjectAsSourceArchive" not in producer_test or "unrelated stage kind" not in producer_test or "TestParseActiveCurrentNativeV24Recipe" not in producer_test or "mismatched direct-commit identity" not in producer_test:
        raise ValidationFailure("V126 producer regression test drift")
    gitcapture = (root / "tools/cmd/capture-native-bootstrap-sources/gitcapture.go").read_text()
    gitcapture_test = (root / "tools/cmd/capture-native-bootstrap-sources/gitcapture_test.go").read_text()
    for fragment in ("io.Copy(io.Discard", "io.LimitReader(body", "Git smart-HTTP response body exceeds byte limit"):
        if fragment not in gitcapture: raise ValidationFailure(f"V126 smart-HTTP drain repair drift: {fragment}")
    if (
        "TestGitObservedBodyCloseDrainsResponse" not in gitcapture_test
        or "TestGitObservedBodyCloseRejectsOversizedResponse" not in gitcapture_test
        or "TestGitObservedBodyCloseRejectsDrainReadError" not in gitcapture_test
    ):
        raise ValidationFailure("V126 smart-HTTP drain regression test drift")
    v118_failure = json.loads((root / V118_FAILURE_PATH).read_bytes())
    if v118_failure.get("attempt_id") != CONSUMED_ATTEMPT_IDS[0] or v118_failure.get("failure_class") != "SEALED_INPUT_ACCESS_INVALID" or v118_failure.get("network_capture_started") is not False:
        raise ValidationFailure("V126 V118 failed attempt evidence drift")
    v119_failure = json.loads((root / V119_FAILURE_PATH).read_bytes())
    if v119_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[1] or v119_failure.get("capture_attempt_id") != "ed42baee6dca3d916dff6d8d43598bd75aff2cbf5ba79e4e28af6463cbbda78a" or v119_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v119_failure.get("failure_message") != "unlisted redirect" or v119_failure.get("network_capture_started") is not True or v119_failure.get("receipt_consumed") is not True or v119_failure.get("retry_performed") is not False or v119_failure.get("http_response_set_bytes") != 0 or v119_failure.get("cas_regular_file_count") != 0:
        raise ValidationFailure("V126 V119 failed attempt evidence drift")
    v120_failure = json.loads((root / V120_FAILURE_PATH).read_bytes())
    if v120_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[2] or v120_failure.get("capture_attempt_id") != "4d43d1dec1bb1522c6b53a1cd29538325b974b6a22fd2098454a043fedaf13f8" or v120_failure.get("failure_class") != "SOURCE_ARTIFACT_DIGEST_MISMATCH" or v120_failure.get("failure_message") != "source archive stage identity mismatch" or v120_failure.get("network_capture_started") is not True or v120_failure.get("receipt_consumed") is not True or v120_failure.get("retry_performed") is not False or v120_failure.get("http_response_set_bytes") != 0 or v120_failure.get("cas_regular_file_count") != 0 or v120_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V126 V120 failed attempt evidence drift")
    v121_failure = json.loads((root / V121_FAILURE_PATH).read_bytes())
    if v121_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[3] or v121_failure.get("capture_attempt_id") != "54976a0f2d2672fa99467f667759116cdf43925ef00100fa987509f715bfbbdf" or v121_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v121_failure.get("failure_message") != "WebPKI VCS identity missing: peeled_commit" or v121_failure.get("network_capture_started") is not True or v121_failure.get("receipt_consumed") is not True or v121_failure.get("retry_performed") is not False or v121_failure.get("http_response_set_bytes") != 0 or v121_failure.get("cas_regular_file_count") != 0 or v121_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V126 V121 failed attempt evidence drift")
    v122_failure = json.loads((root / V122_FAILURE_PATH).read_bytes())
    if v122_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[4] or v122_failure.get("capture_attempt_id") != "1779bb042f1237924532cb67f16a163229d6f4d60f4a18fadbba6ff69ea45ac9" or v122_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v122_failure.get("failure_message") != 'unexpected client error: unexpected requesting "https://sourceware.org/git/glibc.git/info/refs?service=git-upload-pack" status code: 429' or v122_failure.get("network_capture_started") is not True or v122_failure.get("receipt_consumed") is not True or v122_failure.get("retry_performed") is not False or v122_failure.get("http_response_set_bytes") != 0 or v122_failure.get("cas_regular_file_count") != 0 or v122_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V126 V122 failed attempt evidence drift")
    v123_failure = json.loads((root / V123_FAILURE_PATH).read_bytes())
    if v123_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[5] or v123_failure.get("capture_attempt_id") != "3cc995ffc9f90e0473b2d1c492a0d90dd3c9c1fe8e33a52d9da8b19d56287d42" or v123_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v123_failure.get("failure_message") != "error decoding upload-pack response: upload-pack: not our ref 1c9988e52540c844928c6d93ff45305adc2c24a0" or v123_failure.get("network_capture_started") is not True or v123_failure.get("receipt_consumed") is not True or v123_failure.get("retry_performed") is not False or v123_failure.get("http_response_set_bytes") != 0 or v123_failure.get("cas_regular_file_count") != 0 or v123_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V126 V123 failed attempt evidence drift")
    v124_failure = json.loads((root / V124_FAILURE_PATH).read_bytes())
    if v124_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[6] or v124_failure.get("capture_attempt_id") != "d238272ba19f1f783eecc692b96098fce9110672e2d7fe149726fe3074c5e536" or v124_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v124_failure.get("failure_message") != "Git smart-HTTP response body not fully consumed" or v124_failure.get("network_capture_started") is not True or v124_failure.get("receipt_consumed") is not True or v124_failure.get("retry_performed") is not False or v124_failure.get("http_response_set_bytes") != 0 or v124_failure.get("cas_regular_file_count") != 0 or v124_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V126 V124 failed attempt evidence drift")
    v125_failure = json.loads((root / V125_FAILURE_PATH).read_bytes())
    if v125_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[7] or v125_failure.get("capture_attempt_id") != "89af4015113144e0d3e59c965b4fe3f1276de783d945e614f664cfa88a9319e4" or v125_failure.get("failure_class") != "SOURCE_ARTIFACT_SIZE_MISMATCH" or v125_failure.get("failure_message") != "source artifact size mismatch" or v125_failure.get("network_capture_started") is not True or v125_failure.get("receipt_consumed") is not True or v125_failure.get("retry_performed") is not False or v125_failure.get("http_response_set_bytes") != 0 or v125_failure.get("cas_regular_file_count") != 0 or v125_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V126 V125 failed attempt evidence drift")
    diagnostic = json.loads((root / REDIRECT_DIAGNOSTIC_PATH).read_bytes())
    if diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or diagnostic.get("qualification_evidence") is not False or diagnostic.get("redirects_followed") is not False or diagnostic.get("timestamp_state") != "NOT_RECORDED" or len(diagnostic.get("observations", [])) != 4:
        raise ValidationFailure("V126 redirect diagnostic drift")
    glibc_diagnostic = json.loads((root / GLIBC_DIAGNOSTIC_PATH).read_bytes())
    if glibc_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or glibc_diagnostic.get("qualification_evidence") is not False or glibc_diagnostic.get("promotion_evidence") is not False or glibc_diagnostic.get("receipt_present") is not False or glibc_diagnostic.get("timestamp_state") != "NOT_RECORDED" or glibc_diagnostic.get("selected_successor_transport") != "https://gitlab.com/x86-glibc/glibc.git" or len(glibc_diagnostic.get("observations", [])) != 6:
        raise ValidationFailure("V126 glibc mirror diagnostic drift")
    gnu_diagnostic = json.loads((root / GNU_DIAGNOSTIC_PATH).read_bytes())
    if gnu_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or gnu_diagnostic.get("qualification_evidence") is not False or gnu_diagnostic.get("promotion_evidence") is not False or gnu_diagnostic.get("receipt_present") is not False or gnu_diagnostic.get("observed_identity", {}).get("bytes") != GNU_KEYRING_BYTES or gnu_diagnostic.get("observed_identity", {}).get("sha256") != GNU_KEYRING_SHA256 or gnu_diagnostic.get("external_upload_performed") is not False:
        raise ValidationFailure("V126 GNU keyring diagnostic drift")
    recipe = json.loads((root / RECIPE_PATH).read_bytes())
    registry = json.loads((root / REGISTRY_PATH).read_bytes())
    live = next(row for row in recipe.get("acquisition_plan", {}).get("literal_rows", []) if row.get("source_id") == "SL-LIVE-BOOTSTRAP-9A268C4C")
    glibc = next(row for row in recipe.get("acquisition_plan", {}).get("literal_rows", []) if row.get("source_id") == "SL-GLIBC-GIT-1C9988E")
    if recipe.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V24" or recipe.get("recipe_id") != RECIPE_ID or recipe.get("command_registry", {}).get("registry_id") != REGISTRY_ID or registry.get("registry_id") != REGISTRY_ID or live.get("vcs_ref") != "9a268c4c39cae952b268bc86da342be2175f03d4" or live.get("peeled_commit") != "9a268c4c39cae952b268bc86da342be2175f03d4" or live.get("tree") != "a1cdd49e41776ce150b790fe18f93c7611a142ae":
        raise ValidationFailure("V126 recipe or command-registry identity drift")
    if glibc.get("vcs_repository") != "https://gitlab.com/x86-glibc/glibc.git" or glibc.get("initial_origin") != "https://gitlab.com" or glibc.get("initial_path") != "/x86-glibc/glibc.git" or glibc.get("terminal_host") != "gitlab.com" or glibc.get("terminal_path") != "/x86-glibc/glibc.git" or glibc.get("tag_object") != "5d3654a1b7dccb7959df975ab26868612dbcd24e" or glibc.get("peeled_commit") != "1c9988e52540c844928c6d93ff45305adc2c24a0" or glibc.get("tree") != "0fa358553eb3ed41bbebeea5ea153b53b63b75d3" or glibc.get("sha256") != "59cbf8ee4222ab5e0f87fe1cc27852cd881e05ac22c535c9c566bca899aa6870" or glibc.get("expected_size") != 284293120:
        raise ValidationFailure("V126 glibc mirror identity drift")
    gnu_sources = {"SL-GCC-16_1", "SL-BINUTILS-2_46_1", "SL-GMP-6_3", "SL-MPFR-4_2_2", "SL-MPC-1_3_1"}
    observed_gnu_sources = set()
    for source in recipe.get("acquisition_plan", {}).get("literal_rows", []):
        keyrings = [item for item in source.get("authentication_objects", []) if item.get("object_id") == "AUTH-GNU-KEYRING"]
        if not keyrings:
            continue
        if source.get("source_id") not in gnu_sources or len(keyrings) != 1 or keyrings[0].get("bytes") != GNU_KEYRING_BYTES or keyrings[0].get("sha256") != GNU_KEYRING_SHA256:
            raise ValidationFailure("V126 GNU keyring recipe identity drift")
        observed_gnu_sources.add(source["source_id"])
    if observed_gnu_sources != gnu_sources:
        raise ValidationFailure("V126 GNU keyring consumer closure drift")


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    generation = _replace(copy.deepcopy(load_v125_generation(root)))
    _set_generation_identity(generation); _repair_task_contract(generation); _repair_capability(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0: raise ValidationFailure("V126 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v128", "generation": "product-orchestration-v126",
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
        "predecessor_authority_sha256": V125_POINTER_SHA256, "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V126_GENERATION_CACHE, _V126_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V126_GENERATION_CACHE is None or _V126_GENERATION_ROOT != root:
        _V126_GENERATION_CACHE, _V126_GENERATION_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V126_GENERATION_CACHE)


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
        if commands[command_id]["argv"] != argv: raise ValidationFailure(f"V126 {command_id} repair drift")
    if commands["V1-000A.tdd.1"]["environment_refs"] != ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"] or commands["V1-000A.tdd.2"]["environment_refs"] != ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"] or commands["V1-000A.tdd.3"]["environment_refs"]:
        raise ValidationFailure("V126 capture environment binding drift")
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != FOCUSED or "any consumed HOST_I receipt" not in detail["forbidden"] or "V9/V18/V19/V20/V21/V22/V23/V24" not in detail["done"]:
        raise ValidationFailure("V126 V1-000A task detail drift")
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if capability["kind"] != "two-site-fd-only-literal-source-capture" or "no proxy" not in capability["dispatch_requirement"] or capability["receipt_binding"] != ["site_id", "independence_domain", "destination_set_sha256", "recipe_id", "command_registry_id", "network_policy", "credential_absence_proof", "repository_absence_proof", "single_dns_resolution"]:
        raise ValidationFailure("V126 source-capture capability repair drift")
    transition = generation["transition_policy"]
    if transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE or transition.get("authority_repair_root_phase_ids") != list(SOURCE_PHASE_IDS) or transition.get("authority_repair_waiting_external_capability_ids") != [CAPABILITY_ID] or transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS or transition.get("authority_repair_fresh_receipt_required") is not True:
        raise ValidationFailure("V126 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues: raise ValidationFailure("V126 selector identity mismatch: " + ", ".join(selector_issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches: raise ValidationFailure("V126 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation); _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]: raise ValidationFailure(f"V126 {key} digest closure drift")
    predecessor = load_v125_generation(ROOT)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V126 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v125_snapshot(root)
    if generation.get("generation") != "product-orchestration-v126": raise ValidationFailure("V126 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v126", "task_io": "tetra.v1.roadmap.task-io.v126",
        "capabilities": "tetra.v1.external-capabilities.v125", "evidence": "tetra.v1.roadmap.evidence-contracts.v125",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v126", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v126", "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v125",
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema or generation[key].get("generation") != "product-orchestration-v126":
            raise ValidationFailure(f"V126 {key} identity mismatch")
    _validate_repair(root, generation); _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"]); invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if invalidation.get("schema") != "tetra.v1.invalidation-graph.v128" or invalidation.get("phase_nodes") != nodes or invalidation.get("phase_edges") != edges or invalidation.get("phase_topological_order") != order or invalidation.get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V126 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    if scoped.get("schema") != SCOPED_SCHEMA or scoped.get("generation") != "product-orchestration-v126" or scoped.get("task_case_manifests") != [scoped_manifest]:
        raise ValidationFailure("V126 scoped proof registry drift")
    if generation != _build_generation(root): raise ValidationFailure("V126 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V126 native source capture GNU keyring identity repair\n\n"
        "V126 preserves immutable V125 and all eight consumed HOST_I attempts.\n"
        "Native V24 pins the current GNU keyring bytes and digest.\n"
        "It retains the V23 response-drain repair.\n"
        "Recipe V10 and command registry V9 preserve every V23 source archive and transport identity.\n"
        "The V125 size-mismatch receipt is consumed and no same-generation retry is permitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v126", "generation": "product-orchestration-v126", "active_pointer": ACTIVE_POINTER,
        "entries": [{"path": path, "kind": "FILE", "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"} for path in registry_paths],
    }, canonical=True)
    output_rows = [{"task_id": row["task_id"], "locator": row["locator"], "availability_phase": row["availability_phase"], "owner": row["task_id"]} for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({"schema": "tetra.v1.roadmap.output-content-registry.v125", "generation": "product-orchestration-v126", "rows": output_rows, "row_count": len(output_rows)}, canonical=True)
    values[OUTPUT_ORDER[12]] = _appendix().encode(); values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"], canonical=True)
    source_rows = [{"path": path, "bytes_u64": str((root / path).stat().st_size), "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest()} for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({"schema": "tetra.v1.roadmap.generation-closure.v124", "generation": "product-orchestration-v126", "members": closure_members, "member_count": len(closure_members), "source_rows": source_rows, "source_row_count": len(source_rows)}, canonical=True)
    content_rows = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(b"tetra-product-orchestration-v126\0" + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v126", "manifest_version": 126, "generation": "product-orchestration-v126", "active": True,
        "predecessor": {"path": V125_POINTER, "sha256": V125_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
        "native_authority": generation["native_authority"], "content_rows": content_rows, "content_row_count": len(content_rows),
        "source_rows": source_rows, "source_row_count": len(source_rows), "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST", "transition_policy": generation["transition_policy"], "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER: raise ValidationFailure("partial or reordered V126 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]: continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True): raise ValidationFailure(f"noncanonical V126 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {"path": path, "bytes_u64": str(len(outputs[path])), "sha256": hashlib.sha256(outputs[path]).hexdigest()}:
            raise ValidationFailure(f"mixed or stale V126 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {"path": path, "bytes_u64": str(len(payload)), "sha256": hashlib.sha256(payload).hexdigest()}:
            raise ValidationFailure(f"V126 renderer source binding drift: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True); outputs = _render_outputs(root); _validate_output_bytes(root, outputs)
    output_count = len(outputs); generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("authoritative V126 successor differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists(): raise ValidationFailure("pending V126 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v126-stage-", dir=root)); backups = stage / "backups"; backups.mkdir(); published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path; target.parent.mkdir(parents=True, exist_ok=True); target.write_bytes(data)
        journal.write_bytes(_json_bytes({"schema": "tetra.v1.product-orchestration-transaction.v1", "state": "PREPARED", "output_order": list(OUTPUT_ORDER), "active_pointer": ACTIVE_POINTER}, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists(): shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True); os.replace(stage / "outputs" / path, destination); published.append(path)
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("published V126 member differs: " + ", ".join(stale))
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
    parser = argparse.ArgumentParser(description="Product Orchestration V126 GNU keyring identity repair renderer")
    modes = parser.add_mutually_exclusive_group(); modes.add_argument("--check", action="store_true"); modes.add_argument("--write", action="store_true"); modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try: result = write_contract_sources(ROOT) if options.write_contracts else run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v126: {error}", file=os.sys.stderr); return 1
    print(json.dumps(result, sort_keys=True)); return 0


if __name__ == "__main__": raise SystemExit(main())
