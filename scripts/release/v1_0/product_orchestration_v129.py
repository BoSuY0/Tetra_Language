#!/usr/bin/env python3
"""Render V129 with the exact primary-authority signing-subkey repair."""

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
    """The V129 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V128_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v128.py"
V128_POINTER = "docs/contracts/release/v1-authority-manifest.v128.json"
V128_POINTER_SHA256 = "5d647e93d48eea1a7a66d76250916f9d6d167d5b34c58f33c1f52a7018700a87"
V128_SOURCE_COMMIT = "c296792ad0e3d8a33e6184712828026ba68fa1b3"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_primary_authority_subkey_repair_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v27.md"
NATIVE_AUTHORITY_SHA256 = "79e33c5c53f0e54dab577d609bf18709a04f6e7def143b9bdc2e4d2dc7b335de"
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
V126_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v24/failed-attempts/HOST_I-V126-0c2680c0-failure.json"
V127_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v25/failed-attempts/HOST_I-V127-43ba99b4-failure.json"
V128_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v26/failed-attempts/HOST_I-V128-353db23f-failure.json"
REDIRECT_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v18/diagnostics/debian-snapshot-redirects.v1.json"
GLIBC_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v21/diagnostics/glibc-smart-http-mirror-v124.v1.json"
GNU_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v23/diagnostics/gnu-keyring-mutation-v126.v1.json"
GCC_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v24/diagnostics/gcc-sha1-signature-v127.v1.json"
AUTHORITY_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v25/diagnostics/gnu-keyring-target-selection-v128.v1.json"
BINUTILS_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v26/diagnostics/binutils-primary-subkey-v129.v1.json"
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
PREDECESSOR_INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v26/source-intel"
PREDECESSOR_AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v26/source-amd"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v27/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v27/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v13.json"
RECIPE_SHA256 = "7052885a585dad76ada39b80774228c7fb4be98dd627ad753f12e0b4e9335fe9"
RECIPE_ID = "0c62fd50d7b46c992948aeee405b030070fb59323a01e27846a6126190c93614"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v12.json"
REGISTRY_SHA256 = "6669459894835bc333aa48e0b33594326c1ed49c9072191982a7f6845d91283f"
REGISTRY_ID = "80eaf0efb6c410e1c045a08a78d099612285604e0c2ab58ccafb9a5d5fb466f3"
DESTINATION_SET_SHA256 = "c2a082f4de4bdeb7a007766a107814fab03c2e2562d2702b054478f6b0d21f54"
GNU_KEYRING_BYTES = 3687794
GNU_KEYRING_SHA256 = "b136fbe57ade4ee5270ca66c402cae7b50349fd07646b5b3de7962d58d4df608"
GCC_SOURCE_ID = "SL-GCC-16_1"
GCC_AUTHENTICATION_MODE = "OPENPGP_DETACHED_EXACT_SHA1_LEGACY_V1"
GCC_ARCHIVE_BYTES = 102456900
GCC_ARCHIVE_SHA256 = "50efb4d94c3397aff3b0d61a5abd748b4dd31d9d3f2ab7be05b171d36a510f79"
GCC_SIGNATURE_BYTES = 543
GCC_SIGNATURE_SHA256 = "33a851c045ea2ef6f580d82b2abfb1dc75d8b270727800028ca5f40c3b4a4246"
GCC_SIGNER_FINGERPRINT = "D3A93CAD751C2AF4F8C7AD516C35B99309B5FA62"
BINUTILS_SOURCE_ID = "SL-BINUTILS-2_46_1"
BINUTILS_AUTHENTICATION_MODE = "OPENPGP_DETACHED_EXACT_POST_EXPIRY_SUBKEY_V1"
BINUTILS_ARCHIVE_BYTES = 28636456
BINUTILS_ARCHIVE_SHA256 = "e127a709cba24c76de8936cb7083dd768f28cd37eb010492e2f19b71eb1294e4"
BINUTILS_SIGNATURE_BYTES = 395
BINUTILS_SIGNATURE_SHA256 = "43d12006876d390ea1644cfecfad56fc71871b884dcc4826a0af1a101f677d30"
BINUTILS_PRIMARY_FINGERPRINT = "5EF3A41171BB77E6110ED2D01F3D03348DB1A3E2"
BINUTILS_SIGNING_SUBKEY_FINGERPRINT = "25A6BB88DD9B764C6B5541C2738409F520DF9190"
BINUTILS_ISSUER_KEY_ID = "738409F520DF9190"
BINUTILS_SIGNATURE_CREATION_TIME = 1780958567
CONSUMED_ATTEMPT_IDS = [
    "HOST_I-ATTEMPT-453023ed-5f18-47dc-964d-86651cd7af8e",
    "HOST_I-V119-ATTEMPT-4e1cb97a-f7d5-46a3-8afc-01fa2dc1e809",
    "HOST_I-V120-ATTEMPT-cb07b2e7-0cd4-414d-a66a-bec0743b170f",
    "HOST_I-V121-ATTEMPT-411131b6-d228-48aa-b2f7-264baed50fdb",
    "HOST_I-V122-ATTEMPT-7fb23c03-a3e7-4a50-bfe1-2c6ec96ec4e9",
    "HOST_I-V123-ATTEMPT-80e86f7b-71ba-4aed-b661-7c37987ced33",
    "HOST_I-V124-ATTEMPT-f5b009ea-85f1-4caa-8580-6a2b7ccbde3f",
    "HOST_I-V125-ATTEMPT-222ae420-6af8-4494-9249-c6f877d8caa1",
    "HOST_I-V126-ATTEMPT-c5322fea-cebc-4e4c-a740-6b4c7372bd24",
    "HOST_I-V127-ATTEMPT-4b51ea1e-2fa6-4698-8228-4d5b55ea0a0d",
    "HOST_I-V128-ATTEMPT-42ef60cd-51da-401c-bf3e-53b06d657301",
]
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
TASK_ID = "V1-000A"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v129"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v129"


def _load_v128_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v128_for_v129", V128_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V128 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V128 = _load_v128_module()
_BASE = _V128._BASE
_PHASE_PROJECTION = _V128._PHASE_PROJECTION
_DESCENDANTS = _V128._DESCENDANTS
V128_OUTPUT_ORDER = _V128.OUTPUT_ORDER
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v129.json",
    "docs/contracts/release/v1-roadmap-task-io.v129.json",
    "docs/contracts/release/v1-external-capabilities.v128.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v128.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v129.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v129.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v131.json",
    "docs/contracts/release/v1-roadmap-coverage.v129.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v128.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v129.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v128.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v127.json",
    "docs/plans/2026-08-27-tetra-v1-product-orchestration-v129-native-source-capture-primary-authority-subkey-repair-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v129.json",
    "docs/contracts/release/v1-authority-manifest.v129.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V128_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v128_native_source_capture_openpgp_authority_scope_repair_authority_successor_test.py"
)
V129_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v129_native_source_capture_primary_authority_subkey_repair_authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted((
    V128_POINTER,
    "scripts/release/v1_0/product_orchestration_v128.py",
    "scripts/release/v1_0/validate-v1-roadmap-v128.py",
    V128_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v129.py",
    "scripts/release/v1_0/validate-v1-roadmap-v129.py",
    V129_TEST_PATH,
    SUCCESSOR_PATH,
    "docs/architecture/native_source_capture_openpgp_authority_scope_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_gcc_legacy_signature_repair_authority_successor_v1.md",
    "docs/architecture/native_source_capture_gnu_keyring_identity_repair_authority_successor_v1.md",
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
    "docs/architecture/native_toolchain_capsule_v24.md",
    "docs/architecture/native_toolchain_capsule_v25.md",
    "docs/architecture/native_toolchain_capsule_v26.md",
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
    "docs/contracts/release/native-bootstrap-recipe.v11.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v12.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v13.schema.json",
    "docs/contracts/release/native-command-source-registry.v4.schema.json",
    "docs/contracts/release/native-command-source-registry.v5.schema.json",
    "docs/contracts/release/native-command-source-registry.v6.schema.json",
    "docs/contracts/release/native-command-source-registry.v7.schema.json",
    "docs/contracts/release/native-command-source-registry.v8.schema.json",
    "docs/contracts/release/native-command-source-registry.v9.schema.json",
    "docs/contracts/release/native-command-source-registry.v10.schema.json",
    "docs/contracts/release/native-command-source-registry.v11.schema.json",
    "docs/contracts/release/native-command-source-registry.v12.schema.json",
    "docs/release/v1_0/native-bootstrap-recipe.v5.json",
    "docs/release/v1_0/native-bootstrap-recipe.v6.json",
    "docs/release/v1_0/native-bootstrap-recipe.v7.json",
    "docs/release/v1_0/native-bootstrap-recipe.v8.json",
    "docs/release/v1_0/native-bootstrap-recipe.v9.json",
    "docs/release/v1_0/native-bootstrap-recipe.v10.json",
    "docs/release/v1_0/native-bootstrap-recipe.v11.json",
    "docs/release/v1_0/native-bootstrap-recipe.v12.json",
    "docs/release/v1_0/native-command-source-registry.v4.json",
    "docs/release/v1_0/native-command-source-registry.v5.json",
    "docs/release/v1_0/native-command-source-registry.v6.json",
    "docs/release/v1_0/native-command-source-registry.v7.json",
    "docs/release/v1_0/native-command-source-registry.v8.json",
    "docs/release/v1_0/native-command-source-registry.v9.json",
    "docs/release/v1_0/native-command-source-registry.v10.json",
    "docs/release/v1_0/native-command-source-registry.v11.json",
    RECIPE_PATH,
    REGISTRY_PATH,
    "scripts/release/v1_0/native_toolchain_v18_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v20_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v21_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v22_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v23_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v24_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v25_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v26_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v27_source_capture.py",
    "scripts/release/v1_0/render_native_identity_registry.py",
    "tools/scriptstest/release_v10/native_toolchain_v18_source_capture_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v19_source_stage_role_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v20_live_bootstrap_identity_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v21_glibc_mirror_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v22_glibc_complete_mirror_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v23_response_drain_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v24_gnu_keyring_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v25_gcc_legacy_signature_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v26_openpgp_authority_scope_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v27_primary_authority_subkey_successor_test.py",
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
    V126_FAILURE_PATH,
    V127_FAILURE_PATH,
    V128_FAILURE_PATH,
    REDIRECT_DIAGNOSTIC_PATH,
    GLIBC_DIAGNOSTIC_PATH,
    GNU_DIAGNOSTIC_PATH,
    GCC_DIAGNOSTIC_PATH,
    AUTHORITY_DIAGNOSTIC_PATH,
    BINUTILS_DIAGNOSTIC_PATH,
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/plan_algorithms.go",
    "tools/internal/nativebootstrapverify/plan_replay.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
)))
_PATH_REPLACEMENTS = dict(zip(V128_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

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

REPAIR_ROWS_SHA256 = "c3fdbb0bc78b7d4a027b30c41301ebacc33a118b032884865e3a806eaa098618"
SOURCE_PATH_SET_SHA256 = "6f3230ab005e97751fe1d4d510150af4496da99065a3c01842dde205809d1d48"
JOURNAL = ".product-orchestration-v129-transaction.json"
_V128_GENERATION_CACHE: dict[str, Any] | None = None
_V128_GENERATION_ROOT: Path | None = None
_V129_GENERATION_CACHE: dict[str, Any] | None = None
_V129_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V128._json_bytes(value, canonical=canonical)


def _matches_output(path: Path, expected: bytes) -> bool:
    return path.is_file() and path.read_bytes() == expected


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=True).encode()).hexdigest()


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows = (
        (TASK_ID, "binutils_post_expiry", "UNDECLARED", "EXACT_FROZEN_TUPLE_ONLY"),
        (TASK_ID, "capture_consumer_schema_role", "RECIPE_V12", "RECIPE_V13"),
        (TASK_ID, "failed_attempt_receipt", "TEN_CONSUMED", "ELEVEN_CONSUMED_AND_FORBIDDEN"),
        (TASK_ID, "latest_failure", "UNRELATED_KEYRING_BINDING", "PRIMARY_AUTHORITY_SUBKEY_FILTER"),
        (TASK_ID, "openpgp_primary_authority", "EXACT_PRIMARY_ONLY", "EXACT_PRIMARY_WITH_VALID_BOUND_SIGNING_SUBKEY"),
        (TASK_ID, "output_roots", "NATIVE_TOOLCHAIN_V26", "NATIVE_TOOLCHAIN_V27"),
        (TASK_ID, "recipe_registry_destination", "V26_RECIPE_V12_REGISTRY_V11", "V27_RECIPE_V13_REGISTRY_V12"),
        (TASK_ID, "recovery_authority", "V128_RETRY", "V129_FRESH_RECEIPT_GENERATION"),
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()


def _repair_rows_digest() -> str:
    return hashlib.sha256("".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()).hexdigest()


def _path_set_digest() -> str:
    return hashlib.sha256("".join(path + "\n" for path in SOURCE_PATHS).encode()).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v129-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode()); digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V129 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if not path or "\\" in path or pure.is_absolute() or ".." in pure.parts or str(pure) != path or not (root / path).is_file():
            raise ValidationFailure(f"V129 source path is invalid: {path}")


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-primary-authority-subkey-repair-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-PRIMARY-AUTHORITY-SUBKEY-REPAIR-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR", "owner=V1-100",
        f"predecessor_manifest={V128_POINTER}", f"predecessor_sha256={V128_POINTER_SHA256}",
        f"predecessor_source_commit={V128_SOURCE_COMMIT}", f"root_phase={SOURCE_PHASE_ID}",
        f"next_ready_phase={NEXT_READY_PHASE}", "readiness=WAITING_EXTERNAL_CAPABILITY",
        f"capability={CAPABILITY_ID}", "site_count=2", "site_profiles=HOST_I,HOST_A",
        "capture_argv_profile=FD_3_4_5_TO_6_7_8", "verify_argv_profile=FD_3_THROUGH_11",
        "network_policy=DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "fixture_receipts=FORBIDDEN",
        "input_descriptor_access=SEALED_READ_ONLY_REOPEN",
        "output_descriptor_access=NEW_WRITE_ONLY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt=353db23fac740844b95608b95c12e6c0131fee2e47d60aecce06f09d9ea85f99",
        "latest_failed_attempt_failure=SOURCE_SIGNATURE_INVALID:OPENPGP_SIGNATURE_PACKET_ABSENT",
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
        f"repair_diagnostic={BINUTILS_DIAGNOSTIC_PATH}",
        "repair_diagnostic_sha256=17888c52298e9e59c29c10b438124909352459bb45dc37ec7d46b0a08c8fdc34",
        "repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY",
        "openpgp_authority_scope=EXACT_REQUIRED_FINGERPRINT_ENTITY",
        "primary_authority_bound_signing_subkey=ALLOWED_AFTER_FULL_BINDING_VALIDATION",
        "cryptographic_verifier_key=EXACT_RESOLVED_PRIMARY_OR_SUBKEY_FINGERPRINT",
        "generic_post_expiry=FORBIDDEN",
        "binutils_post_expiry=EXACT_FROZEN_TUPLE_ONLY",
        f"binutils_source_id={BINUTILS_SOURCE_ID}",
        f"binutils_authentication_mode={BINUTILS_AUTHENTICATION_MODE}",
        f"binutils_archive_bytes={BINUTILS_ARCHIVE_BYTES}", f"binutils_archive_sha256={BINUTILS_ARCHIVE_SHA256}",
        f"binutils_signature_bytes={BINUTILS_SIGNATURE_BYTES}", f"binutils_signature_sha256={BINUTILS_SIGNATURE_SHA256}",
        f"binutils_primary_fingerprint={BINUTILS_PRIMARY_FINGERPRINT}",
        f"binutils_issuer_subkey_fingerprint={BINUTILS_SIGNING_SUBKEY_FINGERPRINT}",
        f"binutils_issuer_key_id={BINUTILS_ISSUER_KEY_ID}",
        "binutils_signature_type=0", "binutils_public_key_algorithm=22", "binutils_hash_algorithm=10",
        f"binutils_signature_creation_time_unix={BINUTILS_SIGNATURE_CREATION_TIME}",
        f"gcc_source_id={GCC_SOURCE_ID}",
        f"gcc_authentication_mode={GCC_AUTHENTICATION_MODE}",
        f"gcc_archive_bytes={GCC_ARCHIVE_BYTES}", f"gcc_archive_sha256={GCC_ARCHIVE_SHA256}",
        f"gcc_signature_bytes={GCC_SIGNATURE_BYTES}", f"gcc_signature_sha256={GCC_SIGNATURE_SHA256}",
        f"gcc_signer_fingerprint={GCC_SIGNER_FINGERPRINT}",
        "gcc_signature_type=0", "gcc_public_key_algorithm=1", "gcc_hash_algorithm=2",
        "gcc_signature_creation_time_unix=1777541050", "gcc_issuer_key_id=6C35B99309B5FA62",
        "generic_openpgp_sha1=FORBIDDEN", "exact_gcc_sha1_tuple=REQUIRED",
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
        "# Native source capture primary-authority subkey repair authority successor\n\n"
        "V129 preserves immutable V128 and all eleven consumed HOST_I attempts.\n"
        "The V128 HOST_I attempt reached the network once. It skipped the present Binutils signature\n"
        "packet because its issuer is a signing subkey of the pinned primary authority. Its response\n"
        "set and CAS stayed empty. The receipt is consumed and no retry is permitted.\n"
        "V129 selects Native V27. Recipe V13 preserves every V26 archive, authentication object,\n"
        "signature, derivation, and transport identity. Command registry V12 moves only capture and\n"
        "pair verification to the V13 schema role.\n"
        "The producer selects the exact required-fingerprint authority entity. A pinned primary can\n"
        "authorize a valid bound signing subkey in that entity. The exact resolved key performs\n"
        "cryptographic verification. Every entity, binding, issuer, and signature defect fails closed.\n"
        "Generic post-expiry signatures remain forbidden. The Binutils exception binds the exact\n"
        "archive, signature, primary, subkey, algorithms, and creation time. Generic OpenPGP SHA-1\n"
        "remains forbidden. The exact GCC legacy tuple remains the only SHA-1 exception.\n"
        "The destination set and output roots advance with the new authority identities.\n"
        "A fresh external receipt is mandatory for the corrected HOST_I generation.\n"
        "The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,\n"
        "ambient trust store, or retry.\n"
        "The two site receipts must bind distinct lease, attempt, and independence-domain identities.\n"
        "V1-000A evidence is the invalidation root and waits for the two external site receipts.\n"
        "No fixture is promotion evidence.\nNo external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_PRIMARY_AUTHORITY_SUBKEY_REPAIR_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_PRIMARY_AUTHORITY_SUBKEY_REPAIR_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_PRIMARY_AUTHORITY_SUBKEY_REPAIR_ROWS_V1 -->\n```text\n"
        + _repair_rows_projection()
        + "```\n<!-- END TETRA_V1_PRIMARY_AUTHORITY_SUBKEY_REPAIR_ROWS_V1 -->\n"
    )


def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256 or _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V129 frozen source or repair digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V129 decision bytes differ from renderer")


def validate_v128_snapshot(root: Path) -> None:
    global _V128_GENERATION_CACHE, _V128_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V128_POINTER).read_bytes()).hexdigest() != V128_POINTER_SHA256:
        raise ValidationFailure("immutable Product V128 predecessor drift")
    if _V128_GENERATION_CACHE is None or _V128_GENERATION_ROOT != root:
        generation = _V128.load_generation(root)
        _V128_GENERATION_CACHE, _V128_GENERATION_ROOT = generation, root


def load_v128_generation(root: Path) -> dict[str, Any]:
    validate_v128_snapshot(root)
    if _V128_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V128 predecessor is absent")
    return copy.deepcopy(_V128_GENERATION_CACHE)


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
        ("product-orchestration-v128", "product-orchestration-v129"),
        ("tetra.v1.roadmap.task-graph.v128", "tetra.v1.roadmap.task-graph.v129"),
        ("tetra.v1.roadmap.task-io.v128", "tetra.v1.roadmap.task-io.v129"),
        ("tetra.v1.external-capabilities.v127", "tetra.v1.external-capabilities.v128"),
        ("tetra.v1.roadmap.evidence-contracts.v127", "tetra.v1.roadmap.evidence-contracts.v128"),
        ("tetra.v1.roadmap.proof-registry.v128", "tetra.v1.roadmap.proof-registry.v129"),
        ("tetra.v1.roadmap.proof-case-manifest.v128", "tetra.v1.roadmap.proof-case-manifest.v129"),
        ("tetra.v1.roadmap.proof-cases.v128", SCOPED_SCHEMA),
        ("tetra.v1.invalidation-graph.v130", "tetra.v1.invalidation-graph.v131"),
        ("tetra.v1.roadmap.coverage.v128", "tetra.v1.roadmap.coverage.v129"),
        ("tetra.v1.roadmap.local-output-contract-catalog.v127", "tetra.v1.roadmap.local-output-contract-catalog.v128"),
        ("tetra.v1.roadmap-authority-registry.v128", "tetra.v1.roadmap-authority-registry.v129"),
        ("tetra.v1.roadmap.output-content-registry.v127", "tetra.v1.roadmap.output-content-registry.v128"),
        ("tetra.v1.roadmap.generation-closure.v126", "tetra.v1.roadmap.generation-closure.v127"),
        ("tetra.v1.authority-manifest.v128", "tetra.v1.authority-manifest.v129"),
    ): value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v129"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V27",
        "integration_state": "ACTIVE_EXACT_PRIMARY_AUTHORITY_SIGNING_SUBKEY_REPAIR",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v129", "task_io": "tetra.v1.roadmap.task-io.v129",
        "capabilities": "tetra.v1.external-capabilities.v128", "evidence": "tetra.v1.roadmap.evidence-contracts.v128",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v129", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v129",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v128",
    }
    for key, schema in schemas.items(): generation[key].update({"schema": schema, "generation": "product-orchestration-v129"})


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
        if command["argv"] != old: raise ValidationFailure(f"V129 predecessor {command_id} drift")
        command["argv"], command["environment_refs"] = copy.deepcopy(new), environment
    task["evidence_requirements"] = [
        "The HOST_I V27-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The HOST_A V27-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The two capability receipts have distinct lease, attempt and independence-domain identities and bind recipe V13, command registry V12, the exact V27 destination set, no-proxy network policy and credential/repository absence proofs.",
        "The eleven preserved HOST_I failures include the V126 OpenPGP SHA-1 rejection, V127 unrelated subkey-binding rejection and V128 primary-to-subkey prefilter rejection; every receipt is permanently consumed and no same-generation retry occurred.",
        "The receipt-free GCC, authority-scope and Binutils primary-subkey diagnostics remain repair input only and are not qualification or promotion evidence.",
        "Recipe V13 preserves every V26 archive, authentication object, signature, derivation rule and transport locator while changing only the exact Binutils authentication mode and capture-consumer schema roles.",
        "The producer selects exactly one keyring entity by the required full fingerprint, fully validates it, resolves a valid bound signing subkey through the pinned primary authority and passes the exact resolved key to cryptographic verification.",
        "Generic post-expiry signatures remain forbidden; the Binutils exception binds the exact archive, signature, primary, subkey, algorithms, creation time and issuer identities.",
        "Generic OpenPGP SHA-1 remains forbidden; the GCC exception binds the exact archive, signature, signer, algorithms, creation time and issuer identity plus the separate archive SHA-256.",
        "Command registry V12 advances only capture and pair-verification recipe schema roles from V12 to V13 and preserves all other executable rows.",
        "The smart-HTTP observer drains the unread suffix through the same byte counter and SHA-256 under the 64 GiB limit before close, and it still rejects a read error, oversized body or absent EOF.",
        "The launcher passes sealed recipe, CA and keyring inputs through read-only descriptors and creates every regular producer and verifier output through a new write-only descriptor.",
        "The independent fd3-through-fd11 verifier publishes the exact final source lock and pair-validation artifacts only after both candidate locks and CAS roots agree.",
        "No consumed receipt, same-generation retry, fixture, legacy path grammar, proxy, credential, repository mount, ambient trust root, second DNS resolution or retry is promotion evidence.",
    ]
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != OLD_FOCUSED or "manifest-bound launcher" not in detail["implement"][2]:
        raise ValidationFailure("V129 predecessor V1-000A authored route drift")
    detail["focused"] = copy.deepcopy(FOCUSED)
    for path in (
        RUNNER_PATH, RUNNER_TEST_PATH, V119_FAILURE_PATH, V120_FAILURE_PATH,
        V121_FAILURE_PATH, V122_FAILURE_PATH, V123_FAILURE_PATH, V124_FAILURE_PATH,
        V125_FAILURE_PATH, V126_FAILURE_PATH, V127_FAILURE_PATH, V128_FAILURE_PATH, REDIRECT_DIAGNOSTIC_PATH,
        GLIBC_DIAGNOSTIC_PATH, GNU_DIAGNOSTIC_PATH, GCC_DIAGNOSTIC_PATH,
        AUTHORITY_DIAGNOSTIC_PATH, BINUTILS_DIAGNOSTIC_PATH, NATIVE_AUTHORITY_PATH, RECIPE_PATH, REGISTRY_PATH,
        "scripts/release/v1_0/native_toolchain_v25_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v26_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v27_source_capture.py",
        "tools/scriptstest/release_v10/native_toolchain_v25_gcc_legacy_signature_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v26_openpgp_authority_scope_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v27_primary_authority_subkey_successor_test.py",
        "tools/cmd/capture-native-bootstrap-sources/main.go",
        "tools/cmd/capture-native-bootstrap-sources/main_test.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture_test.go",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    ):
        marker = "G:" + path
        if marker not in detail["files"]: detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume only WK-EXE-06's authenticated BootstrapTrustBundleV2, the exact V27 recipe V13, command registry V12 and destination set, and the Native V27 exact primary-authority signing-subkey repair. "
        "Acquire two real current CAP-NATIVE-SOURCE-CAPTURE-V1 receipts for HOST_I and HOST_A with distinct lease, attempt and independence-domain identities. "
        "Use direct anonymous HTTPS with no proxy. Select exactly one OpenPGP authority entity by the required full fingerprint and fully validate it. When that fingerprint is a primary authority, resolve only the primary or a valid bound signing subkey in that entity and pass the exact matched fingerprint to cryptographic verification. Keep generic post-expiry signatures forbidden. Permit post-expiry verification only for the exact Binutils archive, signature, primary, subkey, issuer, algorithm and creation-time tuple. Keep generic OpenPGP SHA-1 forbidden. Permit it only for the exact GCC 16.1 archive, signature, signer, algorithms, creation time and issuer tuple, with the separately pinned archive SHA-256. Require the exact 3,687,794-byte GNU keyring and its pinned SHA-256 for GCC, Binutils, GMP, MPFR and MPC. Preserve every V26 archive, authentication object, signature, derivation and transport identity. Fetch glibc only from the preserved GitLab smart-HTTP mirror path and require the exact frozen tag object, tag target, commit, tree, commit time, normalized archive byte count, and SHA-256. Drain each unread smart-HTTP response suffix through the hashing observer under the exact aggregate byte limit before close. When an authenticated object's verified digest equals its source row's exact digest, classify the staged object as SOURCE_ARCHIVE before digest deduplication; retain every unrelated object role. The manifest-bound launcher verifies the receipts and frozen CA/keyring bytes, reopens sealed recipe/CA/keyring fds 3/4/5 read-only, passes the empty CAS directory on fd 6, and creates the receipt/response outputs on write-only fds 7/8. "
        "After both site trees exist, invoke the independent verifier with exact input fds 3 through 7 and output fds 8 through 11. Publish the final source lock only after candidate-lock and CAS equality succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or pass a producer or verifier input read-write or output read-write. Do not change recipe V13 or registry V12, validate unrelated keyring entities before selecting the required fingerprint entity, accept an absent or ambiguous target authority, accept an unbound or non-signing subkey, pass the primary fingerprint when a subkey signed the archive, permit generic expiry, accept a partial Binutils tuple, permit generic SHA-1, accept a partial GCC tuple, accept a different GCC archive or signature identity, accept a different GNU keyring size or digest, claim that its server path is immutable, use the V20 Sourceware locator or V21 incomplete bminor mirror, split glibc objects across transports, infer a VCS identity from the network, accept a different tag, commit, tree, archive size or digest, bypass the smart-HTTP response observer, ignore a drain error or byte-limit breach, normalize a stage whose verified digest differs from the source row, use an unlisted redirect, uncompressed Debian index path, legacy path-based capture grammar, fixture receipt, proxy, credential helper, repository mount, ambient trust store, mutable ref, second DNS lookup, inferred URL, retry, package script, shell extractor or compiler-produced source byte. "
        "Do not accept producer PASS text or publish externally."
    )
    detail["done"] = (
        "Both real independent site trees bind exact V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27 fd-only capture objects, recipe V13, command registry V12, exact required-fingerprint authority and signing-key resolution, exact Binutils post-expiry tuple, capability receipts, read-only sealed inputs, new write-only outputs and immutable CAS roots. "
        "The independent pair verifier publishes one source lock only after full semantic agreement. Every negative remains fail-closed."
    )


def _repair_capability(generation: dict[str, Any]) -> None:
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if "no proxy" not in capability["dispatch_requirement"] or capability["kind"] != "two-site-fd-only-literal-source-capture":
        raise ValidationFailure("V129 predecessor source-capture capability drift")
    capability.update({
        "kind": "two-site-fd-only-literal-source-capture",
        "dispatch_requirement": (
            "exactly two real current non-fixture site receipts for HOST_I and HOST_A; distinct lease, attempt and independence-domain identities; direct anonymous HTTPS with no proxy, credential, repository mount, ambient trust store or retry; exact V27 recipe V13, command registry V12 and destination set with exact required-fingerprint OpenPGP entity selection, full selected-entity validation, exact primary-or-bound-signing-subkey resolution, generic post-expiry forbidden except the exact Binutils tuple, generic OpenPGP SHA-1 forbidden and the exact GCC 16.1 legacy-signature tuple permitted; pinned 3,687,794-byte GNU keyring SHA-256 and frozen glibc tag, commit, tree and normalized archive identity; bounded smart-HTTP response drain through the hashing observer before close; frozen CA and Debian keyring bindings; one DNS resolution and only recipe-listed redirects, hosts, paths, queries, sizes, hashes and authentication objects"
        ),
        "freshness": "one unexpired single-attempt receipt and one capture generation per site; a failed authority generation consumes its receipt and recovery requires a successor plus fresh receipt; no retry or receipt replay",
        "profile_input": "TD-010F-A8-PRODUCT-CAPSULE-V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27 fd-only recipe V13, command-registry V12, exact required-fingerprint OpenPGP primary-authority signing-subkey resolution, exact Binutils post-expiry tuple, exact GCC legacy-signature, GNU keyring and smart-HTTP response-drain identity preimage",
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
        "generation": "product-orchestration-v129", "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _invalidated_phases(nodes: list[dict[str, Any]], edges: list[dict[str, Any]], order: list[str]) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS: invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "NATIVE_SOURCE_CAPTURE_PRIMARY_AUTHORITY_SUBKEY_REPAIR_AUTHORITY_SUCCESSOR_V1", "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID, "source_phase_ids": list(SOURCE_PHASE_IDS), "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_OPENPGP_PRIMARY_AUTHORITY_SIGNING_SUBKEY_FILTER_DRIFT",
        "observed_failure_codes": ["SEALED_INPUT_ACCESS_INVALID", "SOURCE_SIGNATURE_INVALID", "SOURCE_ARTIFACT_SIZE_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": "353db23fac740844b95608b95c12e6c0131fee2e47d60aecce06f09d9ea85f99",
        "latest_failed_attempt_network_started": True,
        "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_cas_state": "EMPTY",
        "failed_attempt_receipt_state": "ALL_ELEVEN_CONSUMED",
        "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": ["docs/release/v1_0/native-bootstrap-source-lock.v2.json", INTEL_OUTPUT, AMD_OUTPUT],
        "decision_successor_path": SUCCESSOR_PATH, "predecessor_source_commit": V128_SOURCE_COMMIT,
        "predecessor_authority_sha256": V128_POINTER_SHA256, "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(), "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "V27_RECIPE_V13_REGISTRY_V12_DESTINATION_SET_AND_OUTPUT_ROOTS",
        "producer_change": "EXACT_PRIMARY_AUTHORITY_TO_VALID_BOUND_SIGNING_SUBKEY_RESOLUTION_AND_EXACT_CRYPTOGRAPHIC_KEY_SELECTION",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "V27_EXACT_PRIMARY_AUTHORITY_SIGNING_SUBKEY_AND_BINUTILS_POST_EXPIRY_TUPLE_WITH_FRESH_RECEIPT_REQUIRED_AFTER_FAILED_AUTHORITY_GENERATION",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": ["openpgp_primary_authority", "bound_signing_subkey_resolution", "cryptographic_verifier_signing_key", "binutils_authentication_mode", "binutils_post_expiry_tuple", "generic_post_expiry_policy", "gcc_authentication_mode", "gcc_legacy_signature_tuple", "generic_openpgp_sha1_policy", "authentication_object_identities", "source_row_identities", "recipe_registry_destination_identity", "source_capture_output_roots", "failed_attempt_evidence", "consumed_receipt_recovery", "native_authority", "v1_000a_evidence_requirements", "transition_waiting_external_capability"],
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
        V126_FAILURE_PATH: "f6540c797d2e65fbda01ca2c1f395adba9c2980aae6037b4886d0a808faea665",
        V127_FAILURE_PATH: "c148706539060bd6fef4a663cb6270751e93c1a42820c6a0f254c041f534d371",
        V128_FAILURE_PATH: "f541452587e8d9ff5bf1da85341756bd68d5030be2acf73ec0c042116e49b134",
        REDIRECT_DIAGNOSTIC_PATH: "2c884c6cc3cba579dea56efaf200ce43d8a03d15b66cac5edd5505db2dc7cc2a",
        GLIBC_DIAGNOSTIC_PATH: "17fa99e32d2a4a254ea80794c7523914a201e317b61fac162cc0a97ec12e96d0",
        GNU_DIAGNOSTIC_PATH: "cc3d39e9a29ffc5443fa2944c1439fbba6d29304d3969ba732fa0b005ae05579",
        GCC_DIAGNOSTIC_PATH: "951bfd87802b8ce503b72db17b3998de30e11db3e146b3e5a2bea2d93cb58d12",
        AUTHORITY_DIAGNOSTIC_PATH: "55112a6cba5f61025caa39858294ed6f09fbc0d79ba8400ab2e0546e70fdfefb",
        BINUTILS_DIAGNOSTIC_PATH: "17888c52298e9e59c29c10b438124909352459bb45dc37ec7d46b0a08c8fdc34",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem": "d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
    }
    for path, digest in expected.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V129 frozen capture source drift: {path}")
    runner = (root / RUNNER_PATH).read_text()
    for fragment in ("DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "native-bootstrap-recipe.v13.json", RECIPE_SHA256, REGISTRY_ID, DESTINATION_SET_SHA256, INTEL_OUTPUT, AMD_OUTPUT, "--recipe-fd=3", "--response-set-fd=8", "--intel-receipt-fd=3", "--receipt-fd=11", "SOURCE_CAPTURE_SITES_NOT_INDEPENDENT", "syscall.O_RDONLY|syscall.O_CLOEXEC", "newWriteOnlyOutput"):
        if fragment not in runner: raise ValidationFailure(f"V129 launcher semantics drift: {fragment}")
    producer = (root / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
    producer_test = (root / "tools/cmd/capture-native-bootstrap-sources/main_test.go").read_text()
    for fragment in (
        "normalizeSourceArchiveStage(source, digest, &stage)",
        "if digest == source.expectedSHA256",
        'stage.kind = "SOURCE_ARCHIVE"',
        "directCommitComplete",
        'authentication_mode") == "WEBPKI_PLUS_COUNCIL_SHA256_AND_VCS"',
        "contract.ValidateExecutableRecipeV13",
        "allowLegacyGCCSHA1Signature",
        "parsedSignature.hashAlgorithm == 2 && !policy.allowSHA1",
        GCC_AUTHENTICATION_MODE,
        "selectOpenPGPAuthorityEntity",
        "openpgppacket.NewOpaqueReader",
        "resolveOpenPGPAuthoritySigningFingerprint",
        "allowExactBinutilsPostExpirySubkey",
        "allowSigningSubkeyExpiry",
    ):
        if fragment not in producer: raise ValidationFailure(f"V129 producer stage-role repair drift: {fragment}")
    if "TestNormalizeSourceAuthenticationObjectAsSourceArchive" not in producer_test or "unrelated stage kind" not in producer_test or "TestParseActiveCurrentNativeV27Recipe" not in producer_test or "mismatched direct-commit identity" not in producer_test or "TestVerifyDetachedOpenPGPReaderRejectsSHA1UnlessExplicit" not in producer_test or "TestLegacyGCCSHA1PolicyIsExact" not in producer_test or "TestVerifyDetachedOpenPGPIgnoresUnrelatedMalformedSubkeyBinding" not in producer_test or "TestVerifyDetachedOpenPGPPrimaryAuthorityAcceptsBoundSigningSubkey" not in producer_test or "TestVerifyDetachedOpenPGPPostExpirySubkeyRequiresExplicitPolicy" not in producer_test or "TestBinutilsPostExpirySubkeyPolicyIsExact" not in producer_test:
        raise ValidationFailure("V129 producer regression test drift")
    gitcapture = (root / "tools/cmd/capture-native-bootstrap-sources/gitcapture.go").read_text()
    gitcapture_test = (root / "tools/cmd/capture-native-bootstrap-sources/gitcapture_test.go").read_text()
    for fragment in ("io.Copy(io.Discard", "io.LimitReader(body", "Git smart-HTTP response body exceeds byte limit"):
        if fragment not in gitcapture: raise ValidationFailure(f"V129 smart-HTTP drain repair drift: {fragment}")
    if (
        "TestGitObservedBodyCloseDrainsResponse" not in gitcapture_test
        or "TestGitObservedBodyCloseRejectsOversizedResponse" not in gitcapture_test
        or "TestGitObservedBodyCloseRejectsDrainReadError" not in gitcapture_test
    ):
        raise ValidationFailure("V129 smart-HTTP drain regression test drift")
    v118_failure = json.loads((root / V118_FAILURE_PATH).read_bytes())
    if v118_failure.get("attempt_id") != CONSUMED_ATTEMPT_IDS[0] or v118_failure.get("failure_class") != "SEALED_INPUT_ACCESS_INVALID" or v118_failure.get("network_capture_started") is not False:
        raise ValidationFailure("V129 V118 failed attempt evidence drift")
    v119_failure = json.loads((root / V119_FAILURE_PATH).read_bytes())
    if v119_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[1] or v119_failure.get("capture_attempt_id") != "ed42baee6dca3d916dff6d8d43598bd75aff2cbf5ba79e4e28af6463cbbda78a" or v119_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v119_failure.get("failure_message") != "unlisted redirect" or v119_failure.get("network_capture_started") is not True or v119_failure.get("receipt_consumed") is not True or v119_failure.get("retry_performed") is not False or v119_failure.get("http_response_set_bytes") != 0 or v119_failure.get("cas_regular_file_count") != 0:
        raise ValidationFailure("V129 V119 failed attempt evidence drift")
    v120_failure = json.loads((root / V120_FAILURE_PATH).read_bytes())
    if v120_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[2] or v120_failure.get("capture_attempt_id") != "4d43d1dec1bb1522c6b53a1cd29538325b974b6a22fd2098454a043fedaf13f8" or v120_failure.get("failure_class") != "SOURCE_ARTIFACT_DIGEST_MISMATCH" or v120_failure.get("failure_message") != "source archive stage identity mismatch" or v120_failure.get("network_capture_started") is not True or v120_failure.get("receipt_consumed") is not True or v120_failure.get("retry_performed") is not False or v120_failure.get("http_response_set_bytes") != 0 or v120_failure.get("cas_regular_file_count") != 0 or v120_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 V120 failed attempt evidence drift")
    v121_failure = json.loads((root / V121_FAILURE_PATH).read_bytes())
    if v121_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[3] or v121_failure.get("capture_attempt_id") != "54976a0f2d2672fa99467f667759116cdf43925ef00100fa987509f715bfbbdf" or v121_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v121_failure.get("failure_message") != "WebPKI VCS identity missing: peeled_commit" or v121_failure.get("network_capture_started") is not True or v121_failure.get("receipt_consumed") is not True or v121_failure.get("retry_performed") is not False or v121_failure.get("http_response_set_bytes") != 0 or v121_failure.get("cas_regular_file_count") != 0 or v121_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 V121 failed attempt evidence drift")
    v122_failure = json.loads((root / V122_FAILURE_PATH).read_bytes())
    if v122_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[4] or v122_failure.get("capture_attempt_id") != "1779bb042f1237924532cb67f16a163229d6f4d60f4a18fadbba6ff69ea45ac9" or v122_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v122_failure.get("failure_message") != 'unexpected client error: unexpected requesting "https://sourceware.org/git/glibc.git/info/refs?service=git-upload-pack" status code: 429' or v122_failure.get("network_capture_started") is not True or v122_failure.get("receipt_consumed") is not True or v122_failure.get("retry_performed") is not False or v122_failure.get("http_response_set_bytes") != 0 or v122_failure.get("cas_regular_file_count") != 0 or v122_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 V122 failed attempt evidence drift")
    v123_failure = json.loads((root / V123_FAILURE_PATH).read_bytes())
    if v123_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[5] or v123_failure.get("capture_attempt_id") != "3cc995ffc9f90e0473b2d1c492a0d90dd3c9c1fe8e33a52d9da8b19d56287d42" or v123_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v123_failure.get("failure_message") != "error decoding upload-pack response: upload-pack: not our ref 1c9988e52540c844928c6d93ff45305adc2c24a0" or v123_failure.get("network_capture_started") is not True or v123_failure.get("receipt_consumed") is not True or v123_failure.get("retry_performed") is not False or v123_failure.get("http_response_set_bytes") != 0 or v123_failure.get("cas_regular_file_count") != 0 or v123_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 V123 failed attempt evidence drift")
    v124_failure = json.loads((root / V124_FAILURE_PATH).read_bytes())
    if v124_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[6] or v124_failure.get("capture_attempt_id") != "d238272ba19f1f783eecc692b96098fce9110672e2d7fe149726fe3074c5e536" or v124_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v124_failure.get("failure_message") != "Git smart-HTTP response body not fully consumed" or v124_failure.get("network_capture_started") is not True or v124_failure.get("receipt_consumed") is not True or v124_failure.get("retry_performed") is not False or v124_failure.get("http_response_set_bytes") != 0 or v124_failure.get("cas_regular_file_count") != 0 or v124_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 V124 failed attempt evidence drift")
    v125_failure = json.loads((root / V125_FAILURE_PATH).read_bytes())
    if v125_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[7] or v125_failure.get("capture_attempt_id") != "89af4015113144e0d3e59c965b4fe3f1276de783d945e614f664cfa88a9319e4" or v125_failure.get("failure_class") != "SOURCE_ARTIFACT_SIZE_MISMATCH" or v125_failure.get("failure_message") != "source artifact size mismatch" or v125_failure.get("network_capture_started") is not True or v125_failure.get("receipt_consumed") is not True or v125_failure.get("retry_performed") is not False or v125_failure.get("http_response_set_bytes") != 0 or v125_failure.get("cas_regular_file_count") != 0 or v125_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 V125 failed attempt evidence drift")
    v126_failure = json.loads((root / V126_FAILURE_PATH).read_bytes())
    if v126_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[8] or v126_failure.get("capture_attempt_id") != "0c2680c07c97cce76c7fdef0d460562eb3185c225a2564ebb7c2e52202d097ba" or v126_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v126_failure.get("failure_message") != "OpenPGP SHA-1 signature forbidden" or v126_failure.get("network_capture_started") is not True or v126_failure.get("receipt_consumed") is not True or v126_failure.get("retry_performed") is not False or v126_failure.get("http_response_set_bytes") != 0 or v126_failure.get("cas_regular_file_count") != 0 or v126_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 V126 failed attempt evidence drift")
    v127_failure = json.loads((root / V127_FAILURE_PATH).read_bytes())
    if v127_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[9] or v127_failure.get("capture_attempt_id") != "43ba99b487544f05403b24ec271174357a5afae48f171187516e171c56abc88f" or v127_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v127_failure.get("failure_message") != "OpenPGP subkey binding signature invalid" or v127_failure.get("network_capture_started") is not True or v127_failure.get("receipt_consumed") is not True or v127_failure.get("retry_performed") is not False or v127_failure.get("http_response_set_bytes") != 0 or v127_failure.get("cas_regular_file_count") != 0 or v127_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 V127 failed attempt evidence drift")
    v128_failure = json.loads((root / V128_FAILURE_PATH).read_bytes())
    if v128_failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[10] or v128_failure.get("capture_attempt_id") != "353db23fac740844b95608b95c12e6c0131fee2e47d60aecce06f09d9ea85f99" or v128_failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID" or v128_failure.get("failure_message") != "OpenPGP signature packet absent" or v128_failure.get("network_capture_started") is not True or v128_failure.get("receipt_consumed") is not True or v128_failure.get("retry_performed") is not False or v128_failure.get("http_response_set_bytes") != 0 or v128_failure.get("cas_regular_file_count") != 0 or v128_failure.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 V128 failed attempt evidence drift")
    diagnostic = json.loads((root / REDIRECT_DIAGNOSTIC_PATH).read_bytes())
    if diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or diagnostic.get("qualification_evidence") is not False or diagnostic.get("redirects_followed") is not False or diagnostic.get("timestamp_state") != "NOT_RECORDED" or len(diagnostic.get("observations", [])) != 4:
        raise ValidationFailure("V129 redirect diagnostic drift")
    glibc_diagnostic = json.loads((root / GLIBC_DIAGNOSTIC_PATH).read_bytes())
    if glibc_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or glibc_diagnostic.get("qualification_evidence") is not False or glibc_diagnostic.get("promotion_evidence") is not False or glibc_diagnostic.get("receipt_present") is not False or glibc_diagnostic.get("timestamp_state") != "NOT_RECORDED" or glibc_diagnostic.get("selected_successor_transport") != "https://gitlab.com/x86-glibc/glibc.git" or len(glibc_diagnostic.get("observations", [])) != 6:
        raise ValidationFailure("V129 glibc mirror diagnostic drift")
    gnu_diagnostic = json.loads((root / GNU_DIAGNOSTIC_PATH).read_bytes())
    if gnu_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or gnu_diagnostic.get("qualification_evidence") is not False or gnu_diagnostic.get("promotion_evidence") is not False or gnu_diagnostic.get("receipt_present") is not False or gnu_diagnostic.get("observed_identity", {}).get("bytes") != GNU_KEYRING_BYTES or gnu_diagnostic.get("observed_identity", {}).get("sha256") != GNU_KEYRING_SHA256 or gnu_diagnostic.get("external_upload_performed") is not False:
        raise ValidationFailure("V129 GNU keyring diagnostic drift")
    gcc_diagnostic = json.loads((root / GCC_DIAGNOSTIC_PATH).read_bytes())
    observed_signature = gcc_diagnostic.get("observed_signature", {})
    inventory = gcc_diagnostic.get("detached_signature_inventory", {})
    selected = gcc_diagnostic.get("selected_successor", {})
    if gcc_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or gcc_diagnostic.get("qualification_evidence") is not False or gcc_diagnostic.get("promotion_evidence") is not False or gcc_diagnostic.get("receipt_present") is not False or gcc_diagnostic.get("external_upload_performed") is not False or observed_signature.get("source_id") != GCC_SOURCE_ID or observed_signature.get("archive_bytes") != GCC_ARCHIVE_BYTES or observed_signature.get("archive_sha256") != GCC_ARCHIVE_SHA256 or observed_signature.get("signature_bytes") != GCC_SIGNATURE_BYTES or observed_signature.get("signature_sha256") != GCC_SIGNATURE_SHA256 or observed_signature.get("signer_fingerprint") != GCC_SIGNER_FINGERPRINT or observed_signature.get("signature_type") != 0 or observed_signature.get("public_key_algorithm") != 1 or observed_signature.get("hash_algorithm") != 2 or observed_signature.get("creation_time_unix") != 1777541050 or observed_signature.get("issuer_key_id") != "6C35B99309B5FA62" or inventory.get("signature_count") != 19 or inventory.get("sha1_count") != 1 or inventory.get("sha1_source_ids") != [GCC_SOURCE_ID] or selected.get("gcc_authentication_mode") != GCC_AUTHENTICATION_MODE or selected.get("generic_sha1_policy") != "FORBIDDEN":
        raise ValidationFailure("V129 GCC legacy-signature diagnostic drift")
    authority_diagnostic = json.loads((root / AUTHORITY_DIAGNOSTIC_PATH).read_bytes())
    observed_keyring = authority_diagnostic.get("observed_keyring", {})
    observed_failure = authority_diagnostic.get("observed_parser_failure", {})
    selected_authority = authority_diagnostic.get("selected_successor", {})
    if authority_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or authority_diagnostic.get("qualification_evidence") is not False or authority_diagnostic.get("promotion_evidence") is not False or authority_diagnostic.get("receipt_present") is not False or authority_diagnostic.get("external_upload_performed") is not False or observed_keyring.get("bytes") != GNU_KEYRING_BYTES or observed_keyring.get("sha256") != GNU_KEYRING_SHA256 or observed_keyring.get("gpg_public_key_count") != 612 or observed_keyring.get("required_signer_fingerprint") != GCC_SIGNER_FINGERPRINT or observed_keyring.get("required_signer_occurrence_count") != 1 or observed_keyring.get("required_signer_kind") != "PRIMARY_KEY" or observed_failure.get("failure_message") != "OpenPGP subkey binding signature invalid" or observed_failure.get("first_invalid_binding_is_required_primary") is not False or observed_failure.get("first_invalid_binding_is_required_subkey") is not False or selected_authority.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V26" or selected_authority.get("authority_selection") != "OPAQUE_PACKET_ENTITY_SELECTION_BY_EXACT_REQUIRED_FINGERPRINT" or selected_authority.get("target_entity_validation") != "FULL_PRIMARY_CERTIFICATION_REVOCATION_AND_SUBKEY_BINDING_VALIDATION" or selected_authority.get("generic_sha1_policy") != "FORBIDDEN":
        raise ValidationFailure("V129 OpenPGP authority-scope diagnostic drift")
    binutils_diagnostic = json.loads((root / BINUTILS_DIAGNOSTIC_PATH).read_bytes())
    observed_authority = binutils_diagnostic.get("observed_authority", {})
    observed_binutils_signature = binutils_diagnostic.get("observed_signature", {})
    parser_failure = binutils_diagnostic.get("observed_parser_failure", {})
    selected_successor = binutils_diagnostic.get("selected_successor", {})
    if binutils_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY" or binutils_diagnostic.get("qualification_evidence") is not False or binutils_diagnostic.get("promotion_evidence") is not False or binutils_diagnostic.get("receipt_present") is not False or binutils_diagnostic.get("external_upload_performed") is not False or observed_authority.get("required_primary_fingerprint") != BINUTILS_PRIMARY_FINGERPRINT or observed_authority.get("issuer_subkey_fingerprint") != BINUTILS_SIGNING_SUBKEY_FINGERPRINT or observed_authority.get("issuer_subkey_key_id") != BINUTILS_ISSUER_KEY_ID or observed_authority.get("issuer_is_bound_signing_subkey") is not True or observed_binutils_signature.get("source_id") != BINUTILS_SOURCE_ID or observed_binutils_signature.get("bytes") != BINUTILS_SIGNATURE_BYTES or observed_binutils_signature.get("sha256") != BINUTILS_SIGNATURE_SHA256 or observed_binutils_signature.get("creation_time_unix") != BINUTILS_SIGNATURE_CREATION_TIME or observed_binutils_signature.get("issuer_fingerprint") != BINUTILS_SIGNING_SUBKEY_FINGERPRINT or observed_binutils_signature.get("issuer_key_id") != BINUTILS_ISSUER_KEY_ID or observed_binutils_signature.get("signature_type") != 0 or observed_binutils_signature.get("public_key_algorithm") != 22 or observed_binutils_signature.get("hash_algorithm") != 10 or parser_failure.get("failure_message") != "OpenPGP signature packet absent" or parser_failure.get("signature_packet_actually_present") is not True or parser_failure.get("signature_packet_was_skipped") is not True or selected_successor.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V27" or selected_successor.get("generic_post_expiry_policy") != "FORBIDDEN" or selected_successor.get("generic_sha1_policy") != "FORBIDDEN":
        raise ValidationFailure("V129 Binutils primary-authority subkey diagnostic drift")
    recipe = json.loads((root / RECIPE_PATH).read_bytes())
    registry = json.loads((root / REGISTRY_PATH).read_bytes())
    live = next(row for row in recipe.get("acquisition_plan", {}).get("literal_rows", []) if row.get("source_id") == "SL-LIVE-BOOTSTRAP-9A268C4C")
    glibc = next(row for row in recipe.get("acquisition_plan", {}).get("literal_rows", []) if row.get("source_id") == "SL-GLIBC-GIT-1C9988E")
    if recipe.get("decision_id") != "TD-010F-A8-PRODUCT-CAPSULE-V27" or recipe.get("recipe_id") != RECIPE_ID or recipe.get("command_registry", {}).get("registry_id") != REGISTRY_ID or registry.get("registry_id") != REGISTRY_ID or live.get("vcs_ref") != "9a268c4c39cae952b268bc86da342be2175f03d4" or live.get("peeled_commit") != "9a268c4c39cae952b268bc86da342be2175f03d4" or live.get("tree") != "a1cdd49e41776ce150b790fe18f93c7611a142ae":
        raise ValidationFailure("V129 recipe or command-registry identity drift")
    if glibc.get("vcs_repository") != "https://gitlab.com/x86-glibc/glibc.git" or glibc.get("initial_origin") != "https://gitlab.com" or glibc.get("initial_path") != "/x86-glibc/glibc.git" or glibc.get("terminal_host") != "gitlab.com" or glibc.get("terminal_path") != "/x86-glibc/glibc.git" or glibc.get("tag_object") != "5d3654a1b7dccb7959df975ab26868612dbcd24e" or glibc.get("peeled_commit") != "1c9988e52540c844928c6d93ff45305adc2c24a0" or glibc.get("tree") != "0fa358553eb3ed41bbebeea5ea153b53b63b75d3" or glibc.get("sha256") != "59cbf8ee4222ab5e0f87fe1cc27852cd881e05ac22c535c9c566bca899aa6870" or glibc.get("expected_size") != 284293120:
        raise ValidationFailure("V129 glibc mirror identity drift")
    gnu_sources = {"SL-GCC-16_1", "SL-BINUTILS-2_46_1", "SL-GMP-6_3", "SL-MPFR-4_2_2", "SL-MPC-1_3_1"}
    observed_gnu_sources = set()
    for source in recipe.get("acquisition_plan", {}).get("literal_rows", []):
        keyrings = [item for item in source.get("authentication_objects", []) if item.get("object_id") == "AUTH-GNU-KEYRING"]
        if not keyrings:
            continue
        if source.get("source_id") not in gnu_sources or len(keyrings) != 1 or keyrings[0].get("bytes") != GNU_KEYRING_BYTES or keyrings[0].get("sha256") != GNU_KEYRING_SHA256:
            raise ValidationFailure("V129 GNU keyring recipe identity drift")
        observed_gnu_sources.add(source["source_id"])
    if observed_gnu_sources != gnu_sources:
        raise ValidationFailure("V129 GNU keyring consumer closure drift")
    gcc = next(row for row in recipe["acquisition_plan"]["literal_rows"] if row["source_id"] == GCC_SOURCE_ID)
    signatures = [
        item for item in gcc["authentication_objects"]
        if item.get("object_id") == "SIG-GCC-16_1"
    ]
    if gcc.get("authentication_mode") != GCC_AUTHENTICATION_MODE or gcc.get("expected_size") != GCC_ARCHIVE_BYTES or gcc.get("sha256") != GCC_ARCHIVE_SHA256 or len(signatures) != 1 or signatures[0].get("bytes") != GCC_SIGNATURE_BYTES or signatures[0].get("sha256") != GCC_SIGNATURE_SHA256 or signatures[0].get("signer_fingerprint") != GCC_SIGNER_FINGERPRINT:
        raise ValidationFailure("V129 exact GCC legacy-signature tuple drift")
    binutils = next(row for row in recipe["acquisition_plan"]["literal_rows"] if row["source_id"] == BINUTILS_SOURCE_ID)
    binutils_signatures = [
        item for item in binutils["authentication_objects"]
        if item.get("object_id") == "SIG-BINUTILS-2_46_1"
    ]
    if binutils.get("authentication_mode") != BINUTILS_AUTHENTICATION_MODE or binutils.get("expected_size") != BINUTILS_ARCHIVE_BYTES or binutils.get("sha256") != BINUTILS_ARCHIVE_SHA256 or len(binutils_signatures) != 1 or binutils_signatures[0].get("bytes") != BINUTILS_SIGNATURE_BYTES or binutils_signatures[0].get("sha256") != BINUTILS_SIGNATURE_SHA256 or binutils_signatures[0].get("signer_fingerprint") != BINUTILS_PRIMARY_FINGERPRINT:
        raise ValidationFailure("V129 exact Binutils primary-authority signing-subkey tuple drift")


def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    generation = _replace(copy.deepcopy(load_v128_generation(root)))
    _set_generation_identity(generation); _repair_task_contract(generation); _repair_capability(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0: raise ValidationFailure("V129 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v131", "generation": "product-orchestration-v129",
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
        "predecessor_authority_sha256": V128_POINTER_SHA256, "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V129_GENERATION_CACHE, _V129_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V129_GENERATION_CACHE is None or _V129_GENERATION_ROOT != root:
        _V129_GENERATION_CACHE, _V129_GENERATION_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V129_GENERATION_CACHE)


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
        if commands[command_id]["argv"] != argv: raise ValidationFailure(f"V129 {command_id} repair drift")
    if commands["V1-000A.tdd.1"]["environment_refs"] != ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"] or commands["V1-000A.tdd.2"]["environment_refs"] != ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"] or commands["V1-000A.tdd.3"]["environment_refs"]:
        raise ValidationFailure("V129 capture environment binding drift")
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != FOCUSED or "any consumed HOST_I receipt" not in detail["forbidden"] or "V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27" not in detail["done"]:
        raise ValidationFailure("V129 V1-000A task detail drift")
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if capability["kind"] != "two-site-fd-only-literal-source-capture" or "no proxy" not in capability["dispatch_requirement"] or capability["receipt_binding"] != ["site_id", "independence_domain", "destination_set_sha256", "recipe_id", "command_registry_id", "network_policy", "credential_absence_proof", "repository_absence_proof", "single_dns_resolution"]:
        raise ValidationFailure("V129 source-capture capability repair drift")
    transition = generation["transition_policy"]
    if transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE or transition.get("authority_repair_root_phase_ids") != list(SOURCE_PHASE_IDS) or transition.get("authority_repair_waiting_external_capability_ids") != [CAPABILITY_ID] or transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS or transition.get("authority_repair_fresh_receipt_required") is not True:
        raise ValidationFailure("V129 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues: raise ValidationFailure("V129 selector identity mismatch: " + ", ".join(selector_issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches: raise ValidationFailure("V129 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation); _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]: raise ValidationFailure(f"V129 {key} digest closure drift")
    predecessor = load_v128_generation(ROOT)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V129 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v128_snapshot(root)
    if generation.get("generation") != "product-orchestration-v129": raise ValidationFailure("V129 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v129", "task_io": "tetra.v1.roadmap.task-io.v129",
        "capabilities": "tetra.v1.external-capabilities.v128", "evidence": "tetra.v1.roadmap.evidence-contracts.v128",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v129", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v129", "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v128",
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema or generation[key].get("generation") != "product-orchestration-v129":
            raise ValidationFailure(f"V129 {key} identity mismatch")
    _validate_repair(root, generation); _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"]); invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if invalidation.get("schema") != "tetra.v1.invalidation-graph.v131" or invalidation.get("phase_nodes") != nodes or invalidation.get("phase_edges") != edges or invalidation.get("phase_topological_order") != order or invalidation.get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V129 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    if scoped.get("schema") != SCOPED_SCHEMA or scoped.get("generation") != "product-orchestration-v129" or scoped.get("task_case_manifests") != [scoped_manifest]:
        raise ValidationFailure("V129 scoped proof registry drift")
    if generation != _build_generation(root): raise ValidationFailure("V129 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V129 native source capture primary-authority subkey repair\n\n"
        "V129 preserves immutable V128 and all eleven consumed HOST_I attempts.\n"
        "Native V27 resolves a detached signing subkey only through the exact pinned\n"
        "primary authority entity.\n"
        "The exact resolved primary or bound signing subkey performs cryptographic verification.\n"
        "The exact Binutils post-expiry tuple is the only exception to generic expiry rejection.\n"
        "The exact pinned GCC 16.1 signature tuple remains the only SHA-1 exception.\n"
        "Generic OpenPGP SHA-1 remains forbidden.\n"
        "Recipe V13 and command registry V12 preserve every V26 source and executable topology row.\n"
        "The V128 signature-packet rejection receipt is consumed and no same-generation retry is permitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v129", "generation": "product-orchestration-v129", "active_pointer": ACTIVE_POINTER,
        "entries": [{"path": path, "kind": "FILE", "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"} for path in registry_paths],
    }, canonical=True)
    output_rows = [{"task_id": row["task_id"], "locator": row["locator"], "availability_phase": row["availability_phase"], "owner": row["task_id"]} for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({"schema": "tetra.v1.roadmap.output-content-registry.v128", "generation": "product-orchestration-v129", "rows": output_rows, "row_count": len(output_rows)}, canonical=True)
    values[OUTPUT_ORDER[12]] = _appendix().encode(); values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"], canonical=True)
    source_rows = [{"path": path, "bytes_u64": str((root / path).stat().st_size), "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest()} for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({"schema": "tetra.v1.roadmap.generation-closure.v127", "generation": "product-orchestration-v129", "members": closure_members, "member_count": len(closure_members), "source_rows": source_rows, "source_row_count": len(source_rows)}, canonical=True)
    content_rows = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(b"tetra-product-orchestration-v129\0" + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v129", "manifest_version": 129, "generation": "product-orchestration-v129", "active": True,
        "predecessor": {"path": V128_POINTER, "sha256": V128_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
        "native_authority": generation["native_authority"], "content_rows": content_rows, "content_row_count": len(content_rows),
        "source_rows": source_rows, "source_row_count": len(source_rows), "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST", "transition_policy": generation["transition_policy"], "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER: raise ValidationFailure("partial or reordered V129 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]: continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True): raise ValidationFailure(f"noncanonical V129 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {"path": path, "bytes_u64": str(len(outputs[path])), "sha256": hashlib.sha256(outputs[path]).hexdigest()}:
            raise ValidationFailure(f"mixed or stale V129 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {"path": path, "bytes_u64": str(len(payload)), "sha256": hashlib.sha256(payload).hexdigest()}:
            raise ValidationFailure(f"V129 renderer source binding drift: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True); outputs = _render_outputs(root); _validate_output_bytes(root, outputs)
    output_count = len(outputs); generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("authoritative V129 successor differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists(): raise ValidationFailure("pending V129 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v129-stage-", dir=root)); backups = stage / "backups"; backups.mkdir(); published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path; target.parent.mkdir(parents=True, exist_ok=True); target.write_bytes(data)
        journal.write_bytes(_json_bytes({"schema": "tetra.v1.product-orchestration-transaction.v1", "state": "PREPARED", "output_order": list(OUTPUT_ORDER), "active_pointer": ACTIVE_POINTER}, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists(): shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True); os.replace(stage / "outputs" / path, destination); published.append(path)
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("published V129 member differs: " + ", ".join(stale))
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
    parser = argparse.ArgumentParser(description="Product Orchestration V129 exact primary-authority signing-subkey repair renderer")
    modes = parser.add_mutually_exclusive_group(); modes.add_argument("--check", action="store_true"); modes.add_argument("--write", action="store_true"); modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try: result = write_contract_sources(ROOT) if options.write_contracts else run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v129: {error}", file=os.sys.stderr); return 1
    print(json.dumps(result, sort_keys=True)); return 0


if __name__ == "__main__": raise SystemExit(main())
