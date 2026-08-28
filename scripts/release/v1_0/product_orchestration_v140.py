#!/usr/bin/env python3
"""Render V140 with the Native V33 Rust signed-manifest size repair authority."""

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
    """The V140 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V139_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v139.py"
V139_POINTER = "docs/contracts/release/v1-authority-manifest.v139.json"
V139_POINTER_SHA256 = "ff5d1fbcb6c003ef073101369259090bc908cb9755cab3daf3cfbbcef9ffc324"
V139_SOURCE_COMMIT = "4ce7693b791abcac2a291bc5e2f8904a5f9543cb"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_rust_signed_manifest_size_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v33.md"
NATIVE_AUTHORITY_SHA256 = "d5c60a7346953008f0442317ec482aaa8bef7b9a1100f6c5db19f39de4745fa5"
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
V129_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v27/failed-attempts/HOST_I-V129-5cbf8cee-failure.json"
V130_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v28/failed-attempts/HOST_I-V130-33620805-failure.json"
V131_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v29/failed-attempts/HOST_I-V131-4ad8699e-failure.json"
V132_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v30/failed-attempts/HOST_I-V132-7bc06bf1-failure.json"
V133_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v31/failed-attempts/HOST_I-V133-7bfa0c8c-failure.json"
V134_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v32/failed-attempts/HOST_I-V134-0402ad3f-failure.json"
V135_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v32/failed-attempts/HOST_I-V135-0402ad3f-failure.json"
V137_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v32/failed-attempts/HOST_I-V137-69c6ed4c-failure.json"
V138_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v32/failed-attempts/HOST_I-V138-69c6ed4c-failure.json"
V139_FAILURE_PATH = "reports/v1_0/provenance/native-toolchain-v33/failed-attempts/HOST_I-V139-c935dc61-failure.json"
REDIRECT_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v18/diagnostics/debian-snapshot-redirects.v1.json"
GLIBC_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v21/diagnostics/glibc-smart-http-mirror-v124.v1.json"
GNU_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v23/diagnostics/gnu-keyring-mutation-v126.v1.json"
GCC_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v24/diagnostics/gcc-sha1-signature-v127.v1.json"
AUTHORITY_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v25/diagnostics/gnu-keyring-target-selection-v128.v1.json"
BINUTILS_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v26/diagnostics/binutils-primary-subkey-v129.v1.json"
CERTIFY_ONLY_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v27/diagnostics/binutils-certify-only-primary-v130.v1.json"
EXPIRED_PRIMARY_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v28/diagnostics/gnu-expired-primary-v131.v1.json"
HTTP_TERMINAL_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v29/diagnostics/http-terminal-identity-v132.v1.json"
HTTP_USER_AGENT_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v30/diagnostics/http-user-agent-v133.v1.json"
MRUSTC_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v31/diagnostics/mrustc-vcs-identity-v134.v1.json"
NETWORK_DIAGNOSTIC_PATH = "reports/v1_0/provenance/native-toolchain-v32/diagnostics/network-read-timeout-v135.v1.json"
OPENPGP_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v32/diagnostics/"
    "openpgp-signed-payload-size-v136.v1.json"
)
TCP_CONNECT_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v32/diagnostics/"
    "tcp-connect-timeout-v138.v1.json"
)
GNU_MIRROR_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v32/diagnostics/"
    "gnu-mirror-recovery-v139.v1.json"
)
RUST_MANIFEST_DIAGNOSTIC_PATH = (
    "reports/v1_0/provenance/native-toolchain-v33/diagnostics/"
    "rust-signed-channel-manifest-size-v140.v1.json"
)
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v33/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v33/source-amd"
PREDECESSOR_INTEL_OUTPUT = INTEL_OUTPUT
PREDECESSOR_AMD_OUTPUT = AMD_OUTPUT
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v19.json"
RECIPE_SHA256 = "ca9fa224e37f24352b6228ee3f04f050a4ea2e98bbea636ea0a82beb9874ef6f"
RECIPE_ID = "6a08c489183bfbf73754a80d5f5cb415078611aaf9ae6281dac9a4835b543930"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v18.json"
REGISTRY_SHA256 = "c6615daa3a42f21958fb398cedb05254234aa947581ff8e6d6f2d1e3a38c77f0"
REGISTRY_ID = "014d58aabb617ae62ffe375c642702352e7f489ee442786a067942934c13db60"
DESTINATION_SET_SHA256 = "8df992410d371b455fca1601260c010fd7cb9d267ae082a82cd77570eb393417"
SOURCE_CAPTURE_USER_AGENT = "Tetra-Native-Source-Capture/1.0"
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
GNU_EXPIRED_PRIMARY_AUTHENTICATION_MODE = "OPENPGP_DETACHED_EXACT_POST_EXPIRY_PRIMARY_V1"
GMP_SOURCE_ID = "SL-GMP-6_3"
GMP_ARCHIVE_BYTES = 2094196
GMP_ARCHIVE_SHA256 = "a3c2b80201b89e68616f4ad30bc66aee4927c3ce50e33929ca819d5c43538898"
GMP_SIGNATURE_BYTES = 374
GMP_SIGNATURE_SHA256 = "94def8c1a731854de684689126046ec93589147abd4cd0025f12d741d323aa82"
GMP_PRIMARY_FINGERPRINT = "343C2FF0FBEE5EC2EDBEF399F3599FF828C67298"
GMP_ISSUER_KEY_ID = "F3599FF828C67298"
GMP_SIGNATURE_CREATION_TIME = 1690719513
MPC_SOURCE_ID = "SL-MPC-1_3_1"
MPC_ARCHIVE_BYTES = 773573
MPC_ARCHIVE_SHA256 = "ab642492f5cf882b74aa0cb730cd410a81edcdbec895183ce930e706c1c759b8"
MPC_SIGNATURE_BYTES = 119
MPC_SIGNATURE_SHA256 = "1e34f97870c82ba4ba3e96e3f134906e3d1a43b88ed52061bf1b44f3b6ed1991"
MPC_PRIMARY_FINGERPRINT = "AD17A21EF8AED8F1CC02DBD9F7D5C9BF765C61E3"
MPC_ISSUER_KEY_ID = "F7D5C9BF765C61E3"
MPC_SIGNATURE_CREATION_TIME = 1671098382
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
    "HOST_I-V129-ATTEMPT-6ed8518e-a4cb-4a91-a3a7-d4376bea759b",
    "HOST_I-V130-ATTEMPT-35dd911c-e36f-44d9-981d-56c6cb227ceb",
    "HOST_I-V131-ATTEMPT-2a50e9ac-f068-480a-8d9d-01f3771cb34d",
    "HOST_I-V132-ATTEMPT-715856b3-b254-4d6a-b27c-c28101b8ca61",
    "HOST_I-V133-ATTEMPT-21c1db60-3e70-4388-b357-e2bc313a9916",
    "HOST_I-V134-ATTEMPT-43b26d85-1b24-47a8-bd20-2fdb19a4a029",
    "HOST_I-V135-ATTEMPT-fea9e40d-7cab-4592-b822-d567893a3d83",
    "HOST_I-V136-ATTEMPT-0ba1ba36-6ae1-432d-803f-e336309c247f",
    "HOST_I-V137-ATTEMPT-ac514294-c4b9-45a9-97b6-fbab2b21ac95",
    "HOST_I-V138-ATTEMPT-dd2902af-7a1b-4092-a31b-dd676029a2c3",
    "HOST_I-V139-ATTEMPT-88814ff9-90b5-43e1-8a74-d7600eefc6ac",
]
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
TASK_ID = "V1-000A"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v140"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v140"


def _load_v139_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v139_for_v140", V139_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V139 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V139 = _load_v139_module()
_BASE = _V139._BASE
_PHASE_PROJECTION = _V139._PHASE_PROJECTION
_DESCENDANTS = _V139._DESCENDANTS
V139_OUTPUT_ORDER = _V139.OUTPUT_ORDER
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v140.json",
    "docs/contracts/release/v1-roadmap-task-io.v140.json",
    "docs/contracts/release/v1-external-capabilities.v136.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v136.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v140.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v140.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v141.json",
    "docs/contracts/release/v1-roadmap-coverage.v140.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v136.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v140.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v136.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v135.json",
    "docs/plans/2026-08-28-tetra-v1-product-orchestration-v140-"
    "native-source-capture-rust-signed-manifest-size-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v140.json",
    "docs/contracts/release/v1-authority-manifest.v140.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V139_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v139_native_source_capture_gnu_mirror_recovery_"
    "authority_successor_test.py"
)
V140_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v140_native_source_capture_rust_signed_manifest_size_"
    "authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted((
    V139_POINTER,
    "scripts/release/v1_0/product_orchestration_v139.py",
    "scripts/release/v1_0/validate-v1-roadmap-v139.py",
    V139_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v140.py",
    "scripts/release/v1_0/validate-v1-roadmap-v140.py",
    V140_TEST_PATH,
    SUCCESSOR_PATH,
    "docs/architecture/native_source_capture_http_user_agent_authority_successor_v1.md",
    "docs/architecture/native_source_capture_http_terminal_identity_diagnostic_authority_successor_v1.md",
    "docs/architecture/native_source_capture_primary_authority_subkey_repair_authority_successor_v1.md",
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
    "docs/architecture/native_toolchain_capsule_v27.md",
    "docs/architecture/native_toolchain_capsule_v28.md",
    "docs/architecture/native_toolchain_capsule_v29.md",
    "docs/architecture/native_toolchain_capsule_v30.md",
    "docs/architecture/native_toolchain_capsule_v31.md",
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
    "docs/contracts/release/native-bootstrap-recipe.v14.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v15.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v16.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v17.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v18.schema.json",
    "docs/contracts/release/native-bootstrap-recipe.v19.schema.json",
    "docs/contracts/release/native-command-source-registry.v4.schema.json",
    "docs/contracts/release/native-command-source-registry.v5.schema.json",
    "docs/contracts/release/native-command-source-registry.v6.schema.json",
    "docs/contracts/release/native-command-source-registry.v7.schema.json",
    "docs/contracts/release/native-command-source-registry.v8.schema.json",
    "docs/contracts/release/native-command-source-registry.v9.schema.json",
    "docs/contracts/release/native-command-source-registry.v10.schema.json",
    "docs/contracts/release/native-command-source-registry.v11.schema.json",
    "docs/contracts/release/native-command-source-registry.v12.schema.json",
    "docs/contracts/release/native-command-source-registry.v13.schema.json",
    "docs/contracts/release/native-command-source-registry.v14.schema.json",
    "docs/contracts/release/native-command-source-registry.v15.schema.json",
    "docs/contracts/release/native-command-source-registry.v16.schema.json",
    "docs/contracts/release/native-command-source-registry.v17.schema.json",
    "docs/contracts/release/native-command-source-registry.v18.schema.json",
    "docs/release/v1_0/native-bootstrap-recipe.v5.json",
    "docs/release/v1_0/native-bootstrap-recipe.v6.json",
    "docs/release/v1_0/native-bootstrap-recipe.v7.json",
    "docs/release/v1_0/native-bootstrap-recipe.v8.json",
    "docs/release/v1_0/native-bootstrap-recipe.v9.json",
    "docs/release/v1_0/native-bootstrap-recipe.v10.json",
    "docs/release/v1_0/native-bootstrap-recipe.v11.json",
    "docs/release/v1_0/native-bootstrap-recipe.v12.json",
    "docs/release/v1_0/native-bootstrap-recipe.v13.json",
    "docs/release/v1_0/native-bootstrap-recipe.v14.json",
    "docs/release/v1_0/native-bootstrap-recipe.v15.json",
    "docs/release/v1_0/native-bootstrap-recipe.v16.json",
    "docs/release/v1_0/native-bootstrap-recipe.v17.json",
    "docs/release/v1_0/native-command-source-registry.v4.json",
    "docs/release/v1_0/native-command-source-registry.v5.json",
    "docs/release/v1_0/native-command-source-registry.v6.json",
    "docs/release/v1_0/native-command-source-registry.v7.json",
    "docs/release/v1_0/native-command-source-registry.v8.json",
    "docs/release/v1_0/native-command-source-registry.v9.json",
    "docs/release/v1_0/native-command-source-registry.v10.json",
    "docs/release/v1_0/native-command-source-registry.v11.json",
    "docs/release/v1_0/native-command-source-registry.v12.json",
    "docs/release/v1_0/native-command-source-registry.v13.json",
    "docs/release/v1_0/native-command-source-registry.v14.json",
    "docs/release/v1_0/native-command-source-registry.v15.json",
    "docs/release/v1_0/native-command-source-registry.v16.json",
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
    "scripts/release/v1_0/native_toolchain_v28_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v29_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v30_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v31_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v32_source_capture.py",
    "scripts/release/v1_0/native_toolchain_v33_source_capture.py",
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
    "tools/scriptstest/release_v10/native_toolchain_v28_certify_only_primary_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v29_gnu_expired_primary_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v30_http_terminal_diagnostic_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v31_http_user_agent_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v32_mrustc_vcs_identity_successor_test.py",
    "tools/scriptstest/release_v10/native_toolchain_v33_gnu_mirror_recovery_successor_test.py",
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
    V129_FAILURE_PATH,
    V130_FAILURE_PATH,
    V131_FAILURE_PATH,
    V132_FAILURE_PATH,
    V133_FAILURE_PATH,
    V134_FAILURE_PATH,
    V135_FAILURE_PATH,
    V137_FAILURE_PATH,
    V138_FAILURE_PATH,
    V139_FAILURE_PATH,
    REDIRECT_DIAGNOSTIC_PATH,
    GLIBC_DIAGNOSTIC_PATH,
    GNU_DIAGNOSTIC_PATH,
    GCC_DIAGNOSTIC_PATH,
    AUTHORITY_DIAGNOSTIC_PATH,
    BINUTILS_DIAGNOSTIC_PATH,
    CERTIFY_ONLY_DIAGNOSTIC_PATH,
    EXPIRED_PRIMARY_DIAGNOSTIC_PATH,
    HTTP_TERMINAL_DIAGNOSTIC_PATH,
    HTTP_USER_AGENT_DIAGNOSTIC_PATH,
    MRUSTC_DIAGNOSTIC_PATH,
    NETWORK_DIAGNOSTIC_PATH,
    OPENPGP_DIAGNOSTIC_PATH,
    TCP_CONNECT_DIAGNOSTIC_PATH,
    GNU_MIRROR_DIAGNOSTIC_PATH,
    RUST_MANIFEST_DIAGNOSTIC_PATH,
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/plan_algorithms.go",
    "tools/internal/nativebootstrapverify/plan_replay.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
)))
SOURCE_PATHS = tuple(sorted(set((*SOURCE_PATHS, *_V139.SOURCE_PATHS))))
_PATH_REPLACEMENTS = dict(zip(V139_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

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

REPAIR_ROWS_SHA256 = "ca073343375a08463008c1868823e482fc1e1af5cc935abeaf233adfcfb979ea"
SOURCE_PATH_SET_SHA256 = "ceccac5b85ece02e12cd9515621aa43a9da744b59c13551a7ecf5c1e940bdc89"
JOURNAL = ".product-orchestration-v140-transaction.json"
_V139_PREDECESSOR_GENERATION_CACHE: dict[str, Any] | None = None
_V139_PREDECESSOR_GENERATION_ROOT: Path | None = None
_V140_GENERATION_CACHE: dict[str, Any] | None = None
_V140_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V139._json_bytes(value, canonical=canonical)


def _matches_output(path: Path, expected: bytes) -> bool:
    return path.is_file() and path.read_bytes() == expected


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=True).encode()).hexdigest()


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows = (
        (TASK_ID, "acquisition_identity", "V33_OFFICIAL_GNU_MIRROR_LOCATORS", "UNCHANGED"),
        (TASK_ID, "capture_acceptance", "V33_FAIL_CLOSED", "UNCHANGED"),
        (TASK_ID, "failed_attempt_receipt", "TWENTY_ONE_CONSUMED", "TWENTY_TWO_CONSUMED_AND_FORBIDDEN"),
        (TASK_ID, "latest_capture_failure_class", "SOURCE_ARTIFACT_SIZE_MISMATCH", "UNCHANGED"),
        (TASK_ID, "latest_failure_analysis", "SIGNED_CHANNEL_MANIFEST_SIZE_BINDING_MISMATCH", "REPAIRED"),
        (TASK_ID, "latest_failure_source_identity", "SL_RUST_1_90_0_OBSERVED", "UNCHANGED"),
        (TASK_ID, "openpgp_signed_payload_bytes", "SOURCE_ARCHIVE_EXPECTED_BYTES", "SELECTED_MANIFEST_DATA_OBJECT_BYTES"),
        (TASK_ID, "output_roots", "NATIVE_TOOLCHAIN_V33", "UNCHANGED"),
        (TASK_ID, "pair_verifier_authority", "V33_ACTIVE_V32_HISTORICAL", "UNCHANGED"),
        (TASK_ID, "recipe_registry_destination", "V33_RECIPE_V19_REGISTRY_V18", "UNCHANGED"),
        (TASK_ID, "recovery_authority", "V139_RECEIPT_CONSUMED", "V140_PRODUCER_REPAIR_NO_CURRENT_TASK_CAPTURE"),
        (TASK_ID, "transport_policy", "DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "UNCHANGED"),
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()


def _repair_rows_digest() -> str:
    return hashlib.sha256("".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()).hexdigest()


def _path_set_digest() -> str:
    return hashlib.sha256("".join(path + "\n" for path in SOURCE_PATHS).encode()).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v140-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode()); digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V140 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if not path or "\\" in path or pure.is_absolute() or ".." in pure.parts or str(pure) != path or not (root / path).is_file():
            raise ValidationFailure(f"V140 source path is invalid: {path}")


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-rust-signed-manifest-size-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-RUST-SIGNED-MANIFEST-SIZE-"
        "AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR", "owner=V1-100",
        f"predecessor_manifest={V139_POINTER}", f"predecessor_sha256={V139_POINTER_SHA256}",
        f"predecessor_source_commit={V139_SOURCE_COMMIT}", f"root_phase={SOURCE_PHASE_ID}",
        f"next_ready_phase={NEXT_READY_PHASE}", "readiness=WAITING_EXTERNAL_CAPABILITY",
        f"capability={CAPABILITY_ID}", "site_count=2", "site_profiles=HOST_I,HOST_A",
        "capture_argv_profile=FD_3_4_5_TO_6_7_8", "verify_argv_profile=FD_3_THROUGH_11",
        "network_policy=DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "fixture_receipts=FORBIDDEN",
        "input_descriptor_access=SEALED_READ_ONLY_REOPEN", "output_descriptor_access=NEW_WRITE_ONLY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt=c935dc6135329342804439f1c56007039c762e51166823422acf16b4465c7566",
        "latest_failed_attempt_capture_class=SOURCE_ARTIFACT_SIZE_MISMATCH",
        "latest_failed_attempt_analysis=OPENPGP_SIGNED_CHANNEL_MANIFEST_SIZE_BINDING_MISMATCH",
        "latest_failed_attempt_source_id=SL-RUST-1_90_0",
        "latest_failed_attempt_signed_payload_consumed_bytes=948974",
        "latest_failed_attempt_signed_payload_expected_bytes_used=272348992",
        "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_response_set=EMPTY", "latest_failed_attempt_cas=EMPTY",
        f"latest_failed_attempt_evidence={V139_FAILURE_PATH}",
        "latest_failed_attempt_evidence_sha256=7368705bbdace6b3c1f01e5c45f500b88f6b0a99c9583527d713f64831799864",
        "latest_failed_attempt_run_log_sha256=e756712fb8099356b16e56e98295ab53bb0c3fd1fa4c1af17de40a03112dcd15",
        "latest_failed_attempt_exit_evidence=FAILURE_RECEIPT_AND_LAUNCHER_LOG_OUTER_STATUS_HANDLER_FAILED",
        f"native_authority={NATIVE_AUTHORITY_PATH}", f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        "native_authority_change=NONE_KEEP_V33_GNU_MIRROR_SUCCESSOR",
        "current_task_capture=FORBIDDEN_ONE_ATTEMPT_EXHAUSTED",
        "future_capture=SEPARATE_AUTHORITY_AND_FRESH_EXTERNAL_RECEIPT_REQUIRED",
        "distinct_lease_attempt_independence_domains=REQUIRED",
        f"recipe={RECIPE_PATH}", f"recipe_sha256={RECIPE_SHA256}", f"recipe_id={RECIPE_ID}",
        f"command_registry={REGISTRY_PATH}", f"command_registry_sha256={REGISTRY_SHA256}",
        f"command_registry_id={REGISTRY_ID}", f"destination_set_sha256={DESTINATION_SET_SHA256}",
        f"repair_diagnostic={RUST_MANIFEST_DIAGNOSTIC_PATH}",
        "repair_diagnostic_sha256=d74065b712c780a8f9b44e8a4ad5fe94e556893e523345be8c12a1ae77ea86f7",
        "repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY",
        "acquisition_identity_change=NONE",
        "capture_acceptance_change=NONE",
        "capture_producer_change=SIGNED_CHANNEL_MANIFEST_EXPECTED_BYTES_USE_SELECTED_DATA_OBJECT",
        "capture_producer_sha256=e4c8dc7d982c601f8a79ca7714725c3e34ed4f980aa3701eba962b1d72b18f16",
        "transport_policy_change=NONE",
        "mrustc_peeled_commit=2d14b09a7e75166bec4413f48f61e3b3cd4de8ca",
        "mrustc_tree=7a2135bf0768053832312e17c2568005f61d9dec",
        "pair_verifier_active_authority=V33", "pair_verifier_v28_v32=HISTORICAL_REPLAY",
        "terminal_acceptance_policy=UNCHANGED_FAIL_CLOSED",
        f"http_user_agent={SOURCE_CAPTURE_USER_AGENT}", "http_user_agent_scope=EVERY_HTTPS_GET",
        "accept_encoding=identity", "source_locator_change=NONE_KEEP_V33_GNU_MIRROR", "redirect_change=NONE",
        "generic_post_expiry=FORBIDDEN", "gmp_post_expiry=EXACT_FROZEN_TUPLE_ONLY",
        "mpc_post_expiry=EXACT_FROZEN_TUPLE_ONLY", "binutils_post_expiry=EXACT_FROZEN_TUPLE_ONLY",
        "generic_openpgp_sha1=FORBIDDEN", "exact_gcc_sha1_tuple=REQUIRED",
        "smart_http_close_policy=BOUNDED_DRAIN_THROUGH_HASHING_OBSERVER_THEN_CLOSE_V1",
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
        "# Native source capture Rust signed-manifest size authority successor\n\n"
        "V140 preserves immutable V139 and all twenty-two consumed HOST_I attempts.\n"
        "The single V139 Intel attempt passed the prior GNU TCP blocker and reached Rust.\n"
        "It consumed the complete 948,974-byte signed channel manifest, but the producer\n"
        "incorrectly compared that count with the 272,348,992-byte source archive authority.\n"
        "V140 binds the signed payload count to the selected MANIFEST authentication object.\n"
        "Recipe V19, registry V18, Native V33, locators, hashes, signatures, derivations,\n"
        "topology, transport policy, output roots, and fail-closed acceptance do not change.\n"
        "The one capture allowed by this task is consumed. No second capture is authorized.\n"
        "A future capture needs a separate authority and a fresh receipt. AMD still waits\n"
        "for Intel success. No external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_RUST_SIGNED_MANIFEST_SIZE_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_RUST_SIGNED_MANIFEST_SIZE_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_RUST_SIGNED_MANIFEST_SIZE_ROWS_V1 -->\n```text\n"
        + _repair_rows_projection()
        + "```\n<!-- END TETRA_V1_RUST_SIGNED_MANIFEST_SIZE_ROWS_V1 -->\n"
    )

def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256 or _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V140 frozen source or repair digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V140 decision bytes differ from renderer")


def validate_v139_snapshot(root: Path) -> None:
    global _V139_PREDECESSOR_GENERATION_CACHE, _V139_PREDECESSOR_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V139_POINTER).read_bytes()).hexdigest() != V139_POINTER_SHA256:
        raise ValidationFailure("immutable Product V139 predecessor drift")
    if _V139_PREDECESSOR_GENERATION_CACHE is None or _V139_PREDECESSOR_GENERATION_ROOT != root:
        generation = _V139.load_generation(root)
        _V139_PREDECESSOR_GENERATION_CACHE, _V139_PREDECESSOR_GENERATION_ROOT = generation, root


def load_v139_generation(root: Path) -> dict[str, Any]:
    validate_v139_snapshot(root)
    if _V139_PREDECESSOR_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V139 predecessor is absent")
    return copy.deepcopy(_V139_PREDECESSOR_GENERATION_CACHE)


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
        ("product-orchestration-v139", "product-orchestration-v140"),
        ("tetra.v1.roadmap.task-graph.v139", "tetra.v1.roadmap.task-graph.v140"),
        ("tetra.v1.roadmap.task-io.v139", "tetra.v1.roadmap.task-io.v140"),
        ("tetra.v1.external-capabilities.v135", "tetra.v1.external-capabilities.v136"),
        ("tetra.v1.roadmap.evidence-contracts.v135", "tetra.v1.roadmap.evidence-contracts.v136"),
        ("tetra.v1.roadmap.proof-registry.v139", "tetra.v1.roadmap.proof-registry.v140"),
        ("tetra.v1.roadmap.proof-case-manifest.v139", "tetra.v1.roadmap.proof-case-manifest.v140"),
        ("tetra.v1.roadmap.proof-cases.v139", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.invalidation-dag.v140", "tetra.v1.roadmap.invalidation-dag.v141"),
        ("tetra.v1.roadmap.coverage.v139", "tetra.v1.roadmap.coverage.v140"),
        (
            "tetra.v1.roadmap.local-output-contract-catalog.v135",
            "tetra.v1.roadmap.local-output-contract-catalog.v136",
        ),
        ("tetra.v1.roadmap-authority-registry.v139", "tetra.v1.roadmap-authority-registry.v140"),
        ("tetra.v1.roadmap.output-content-registry.v135", "tetra.v1.roadmap.output-content-registry.v136"),
        ("tetra.v1.roadmap.generation-closure.v134", "tetra.v1.roadmap.generation-closure.v135"),
        ("tetra.v1.authority-manifest.v139", "tetra.v1.authority-manifest.v140"),
    ): value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v140"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V33",
        "integration_state": "ACTIVE_RUST_SIGNED_CHANNEL_MANIFEST_SIZE_RECOVERY",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v140", "task_io": "tetra.v1.roadmap.task-io.v140",
        "capabilities": "tetra.v1.external-capabilities.v136",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v136",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v140", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v140",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v136",
    }
    for key, schema in schemas.items(): generation[key].update({"schema": schema, "generation": "product-orchestration-v140"})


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
        if command["argv"] != old: raise ValidationFailure(f"V140 predecessor {command_id} drift")
        command["argv"], command["environment_refs"] = copy.deepcopy(new), environment
    task["evidence_requirements"] = [
        "The HOST_I V33-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The HOST_A V33-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The two capability receipts have distinct lease, attempt and independence-domain identities and bind recipe V19, command registry V18, the exact V33 destination set, no-proxy network policy and credential/repository absence proofs.",
        "The twenty-two preserved HOST_I failures include the V136, V137 and V138 TCP connect timeouts and the V139 Rust signed-manifest size-binding failure; every receipt is permanently consumed and no same-generation retry occurred.",
        "The V139 failure preserves SOURCE_ARTIFACT_SIZE_MISMATCH, source SL-RUST-1_90_0, consumed=948974, expected=272348992, the empty response set and CAS, the launcher outer-status-handler error, and the reconstructed status evidence.",
        "The independent report-only diagnosis binds the inaccessible ftp.gnu.org TCP path and the reachable GNU-listed sunsite.icm.edu.pl mirror without claiming the exact drop actor.",
        "Native V33 changes exactly five GNU literal source locators and their authentication-object locators; expected bytes, digests, signatures, authentication modes, derivation rows and executable topology remain unchanged.",
        "For OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1, the producer binds the signed payload byte count to the selected MANIFEST authentication object rather than the source archive; fail-closed signature and source-hash acceptance remain unchanged.",
        "Every producer HTTPS GET sends the exact User-Agent Tetra-Native-Source-Capture/1.0 and Accept-Encoding identity.",
        "The terminal identity acceptance policy remains fail-closed and unchanged.",
        "Generic post-expiry signatures remain forbidden; the exact GMP, MPC and Binutils exceptions remain unchanged.",
        "Generic OpenPGP SHA-1 remains forbidden; the exact GCC exception remains unchanged.",
        "Command registry V18 moves only the capture and pair-verifier recipe roles to V19.",
        "The independent pair verifier selects V33 and accepts V32 only as a historical replay authority.",
        "The launcher passes sealed recipe, CA and keyring inputs through read-only descriptors and creates every producer and verifier output through a new write-only descriptor.",
        "The independent fd3-through-fd11 verifier publishes the exact final source lock only after both candidate locks and CAS roots agree.",
        "The one Intel attempt authorized for the current task is consumed, so no V140 capture is authorized here. A future Intel capture needs separate authority and a fresh receipt. AMD must not start until Intel succeeds. No consumed receipt, retry, fixture, proxy, credential, repository mount, ambient trust root or second DNS resolution is promotion evidence.",
    ]
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != OLD_FOCUSED or "manifest-bound launcher" not in detail["implement"][2]:
        raise ValidationFailure("V140 predecessor V1-000A authored route drift")
    detail["focused"] = copy.deepcopy(FOCUSED)
    for path in (
        RUNNER_PATH, RUNNER_TEST_PATH, V119_FAILURE_PATH, V120_FAILURE_PATH,
        V121_FAILURE_PATH, V122_FAILURE_PATH, V123_FAILURE_PATH, V124_FAILURE_PATH,
        V125_FAILURE_PATH, V126_FAILURE_PATH, V127_FAILURE_PATH, V128_FAILURE_PATH,
        V129_FAILURE_PATH, V130_FAILURE_PATH, V131_FAILURE_PATH, V132_FAILURE_PATH,
        V133_FAILURE_PATH, V134_FAILURE_PATH, V135_FAILURE_PATH, V137_FAILURE_PATH,
        V138_FAILURE_PATH, V139_FAILURE_PATH,
        REDIRECT_DIAGNOSTIC_PATH,
        GLIBC_DIAGNOSTIC_PATH, GNU_DIAGNOSTIC_PATH, GCC_DIAGNOSTIC_PATH,
        AUTHORITY_DIAGNOSTIC_PATH, BINUTILS_DIAGNOSTIC_PATH,
        CERTIFY_ONLY_DIAGNOSTIC_PATH, EXPIRED_PRIMARY_DIAGNOSTIC_PATH,
        HTTP_TERMINAL_DIAGNOSTIC_PATH, HTTP_USER_AGENT_DIAGNOSTIC_PATH,
        MRUSTC_DIAGNOSTIC_PATH, NETWORK_DIAGNOSTIC_PATH,
        OPENPGP_DIAGNOSTIC_PATH, TCP_CONNECT_DIAGNOSTIC_PATH,
        GNU_MIRROR_DIAGNOSTIC_PATH, RUST_MANIFEST_DIAGNOSTIC_PATH,
        NATIVE_AUTHORITY_PATH, RECIPE_PATH, REGISTRY_PATH,
        "scripts/release/v1_0/native_toolchain_v25_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v26_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v27_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v28_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v29_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v30_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v31_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v32_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v33_source_capture.py",
        "tools/scriptstest/release_v10/native_toolchain_v25_gcc_legacy_signature_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v26_openpgp_authority_scope_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v27_primary_authority_subkey_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v28_certify_only_primary_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v29_gnu_expired_primary_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v30_http_terminal_diagnostic_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v31_http_user_agent_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v32_mrustc_vcs_identity_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v33_gnu_mirror_recovery_successor_test.py",
        "tools/cmd/capture-native-bootstrap-sources/main.go",
        "tools/cmd/capture-native-bootstrap-sources/main_test.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture_test.go",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    ):
        marker = "G:" + path
        if marker not in detail["files"]: detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume only WK-EXE-06's authenticated BootstrapTrustBundleV2 and the exact Native V33 recipe V19, command registry V18 and destination set. "
        "Treat all twenty-two consumed attempts as immutable repair input. The V139 attempt passed the GNU blocker and exposed a Rust signed-channel manifest size-binding defect. "
        "Bind the signed payload count to the selected MANIFEST authentication object's exact bytes for OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1. Preserve all locators, expected source bytes, hashes, authentication, derivation and executable identities. "
        "The current task permits no second capture. A future task must create separate authority and a fresh CAP-NATIVE-SOURCE-CAPTURE-V1 receipt. Do not start AMD before Intel succeeds. "
        "Send User-Agent: Tetra-Native-Source-Capture/1.0 and Accept-Encoding: identity on every producer HTTPS GET. "
        "Keep terminal acceptance fail-closed. The manifest-bound launcher verifies the receipts and frozen CA/keyring bytes, reopens sealed recipe/CA/keyring fds 3/4/5 read-only, passes the empty CAS directory on fd 6, and creates the receipt/response outputs on write-only fds 7/8. "
        "After both site trees exist, invoke the V33 independent verifier with exact input fds 3 through 7 and output fds 8 through 11. Publish the final source lock only after candidate-lock and CAS equality succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt or run another capture in the current task. Do not change any source locator, expected source size, hash, authentication identity, derivation, signature policy or executable topology. "
        "Do not include a terminal query, user information or credential in a failure diagnostic. Do not use a fixture receipt, proxy, credential helper, repository mount, ambient trust store, mutable ref, second DNS lookup, inferred URL, retry, package script, shell extractor or compiler-produced source byte. "
        "Do not start AMD before Intel succeeds. Do not accept producer PASS text or publish externally."
    )
    detail["done"] = (
        "Both real independent site trees bind exact V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32/V33 fd-only capture objects, recipe V19, command registry V18, the GNU mirror locators, exact signed-manifest byte authority, exact HTTP user agent, exact preserved OpenPGP exceptions, capability receipts, read-only sealed inputs, new write-only outputs and immutable CAS roots. "
        "The independent pair verifier publishes one source lock only after full semantic agreement. Every negative remains fail-closed."
    )


def _repair_capability(generation: dict[str, Any]) -> None:
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if "no proxy" not in capability["dispatch_requirement"] or capability["kind"] != "two-site-fd-only-literal-source-capture":
        raise ValidationFailure("V140 predecessor source-capture capability drift")
    capability.update({
        "kind": "two-site-fd-only-literal-source-capture",
        "dispatch_requirement": (
            "for a future separately authorized capture, exactly two real current non-fixture site receipts for HOST_I and HOST_A; distinct lease, attempt and independence-domain identities; direct anonymous HTTPS with no proxy, credential, repository mount, ambient trust store or retry; exact V33 recipe V19, command registry V18 and destination set; five GNU source rows and their authentication objects use the selected GNU mirror while every expected source size, digest, authentication identity, derivation and executable row stays unchanged; signed-channel OpenPGP payload bytes bind to the selected MANIFEST authentication object; exact User-Agent Tetra-Native-Source-Capture/1.0 and Accept-Encoding identity on every HTTPS GET; frozen CA and Debian keyring bindings; one DNS resolution and only recipe-listed redirects, hosts, paths, queries, sizes, hashes and authentication objects"
        ),
        "freshness": "one unexpired single-attempt receipt and one capture generation per site; the V139 Rust signed-manifest size failure consumed its receipt; the current task's one-attempt allowance is exhausted; any future Intel capture requires separate authority and one fresh receipt; no retry or receipt replay; AMD waits for Intel success",
        "profile_input": "TD-010F-A8-PRODUCT-CAPSULE-V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32/V33 fd-only Native V33 recipe V19, command-registry V18, destination set and output roots; five GNU mirror locators; selected MANIFEST authentication-object byte authority; unchanged expected source bytes, digests, authentication identities, derivations and executable topology; exact HTTP user agent",
        "receipt_binding": [
            "site_id", "independence_domain", "destination_set_sha256", "recipe_id",
            "command_registry_id", "network_policy", "credential_absence_proof",
            "repository_absence_proof", "single_dns_resolution",
        ],
        "invalidation": [
            "lease-expiry-or-replay", "site-or-independence-domain-alias", "recipe-registry-or-destination-drift",
            "dns-or-redirect-retry", "credential-repository-proxy-or-trust-policy-drift", "fixture-receipt",
            "descriptor-access-drift", "consumed-receipt-reuse", "terminal-diagnostic-query-disclosure",
            "http-user-agent-drift",
            "mrustc-vcs-identity-drift", "pair-verifier-authority-drift",
            "transient-network-read-failure-consumed-receipt",
            "openpgp-payload-size-failure-consumed-receipt",
            "openpgp-payload-size-diagnostic-context-drift",
            "tcp-connect-timeout-consumed-receipt",
            "gnu-mirror-locator-drift",
            "signed-channel-manifest-byte-authority-drift",
        ],
    })

def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    return {
        "schema": SCOPED_SCHEMA, "product_task_count": 1, "bootstrap_task_count": 0,
        "unified_task_count": 1, "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v140", "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _invalidated_phases(nodes: list[dict[str, Any]], edges: list[dict[str, Any]], order: list[str]) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS: invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "NATIVE_SOURCE_CAPTURE_RUST_SIGNED_MANIFEST_SIZE_"
        "AUTHORITY_SUCCESSOR_V1", "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID, "source_phase_ids": list(SOURCE_PHASE_IDS), "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_SIGNED_CHANNEL_MANIFEST_SIZE_BINDING_REQUIRES_PRODUCER_REPAIR",
        "observed_failure_codes": ["SEALED_INPUT_ACCESS_INVALID", "SOURCE_SIGNATURE_INVALID", "SOURCE_ARTIFACT_SIZE_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": "c935dc6135329342804439f1c56007039c762e51166823422acf16b4465c7566",
        "latest_failed_attempt_capture_class": "SOURCE_ARTIFACT_SIZE_MISMATCH",
        "latest_failed_attempt_analysis": "OPENPGP_SIGNED_CHANNEL_MANIFEST_SIZE_BINDING_MISMATCH",
        "latest_failed_attempt_network_started": True, "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_transport_state": "GNU_MIRROR_PASSED_RUST_MANIFEST_REACHED",
        "latest_failed_attempt_cas_state": "EMPTY",
        "latest_failed_attempt_source_identity_state": "SL_RUST_1_90_0_OBSERVED",
        "latest_failed_attempt_signed_payload_counts_state": "CONSUMED_948974_EXPECTED_USED_272348992",
        "failed_attempt_receipt_state": "ALL_TWENTY_TWO_CONSUMED", "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": ["docs/release/v1_0/native-bootstrap-source-lock.v2.json", INTEL_OUTPUT, AMD_OUTPUT],
        "decision_successor_path": SUCCESSOR_PATH, "predecessor_source_commit": V139_SOURCE_COMMIT,
        "predecessor_authority_sha256": V139_POINTER_SHA256, "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(), "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "NONE_KEEP_V33_RECIPE_V19_REGISTRY_V18_DESTINATION_SET_AND_OUTPUT_ROOTS",
        "producer_change": "SIGNED_CHANNEL_MANIFEST_EXPECTED_BYTES_USE_SELECTED_DATA_OBJECT",
        "producer_acceptance_change": "NONE_KEEP_FAIL_CLOSED",
        "transport_policy_change": "NONE_KEEP_DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "CURRENT_TASK_CAPTURE_FORBIDDEN_FUTURE_SEPARATE_AUTHORITY_AND_FRESH_RECEIPT_REQUIRED",
        "pair_verifier_change": "NONE_KEEP_V33_ACTIVE_WITH_V32_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": [
            "actual_capture_failure_class", "rust_signed_channel_manifest_size_binding",
            "raw_log_sha256_binding", "reconstructed_exit_status_binding",
            "outer_status_handler_failure_binding",
            "selected_manifest_data_object_byte_authority",
            "failed_attempt_evidence", "consumed_receipt_recovery",
            "preserved_v139_gnu_mirror_locator_successor",
            "no_current_task_capture", "v1_000a_evidence_requirements",
            "transition_waiting_external_capability",
        ],
        "repair_row_count": len(REPAIR_ROWS), "repair_row_set_sha256": REPAIR_ROWS_SHA256,
        "waiting_external_capability_ids": [CAPABILITY_ID], "external_publication_authorized": False,
        "prior_bootstrap_trust_reusable": True, "prior_product_implementation_reusable_outside_invalidation": True,
        "prior_product_evidence_reusable": False, "invalidated_phase_ids": invalidated, "invalidated_phase_count": len(invalidated),
    }

def _validate_source_semantics(root: Path) -> None:
    expected = {
        NATIVE_AUTHORITY_PATH: NATIVE_AUTHORITY_SHA256,
        RECIPE_PATH: RECIPE_SHA256,
        REGISTRY_PATH: REGISTRY_SHA256,
        V131_FAILURE_PATH: "3c05d0fd9f79f6b4d3c413da850f57c3e6bc9a930bb60b13ff010de993f71c18",
        V132_FAILURE_PATH: "bdaae8b79e5058c58df1bd2e59387a2d8a2e1934299261629d12237339cc840f",
        V133_FAILURE_PATH: "82d0a4c01ab22048b65b45296e7d471b3776e6e647d50c083c894772fa23705f",
        V134_FAILURE_PATH: "fc1f135008b9976243f596c624a0fd7ecee6d90a5edd04a55b53a1eaac7f78db",
        V135_FAILURE_PATH: "3a207fac59eb058da6e8e703930cd3cc2d9224ddf34341c8230a9fd7f3e5a0e2",
        V138_FAILURE_PATH: "677c766c1daa26246d7856b467fa51a315f603697a3091fdf391f489b6769010",
        V139_FAILURE_PATH: "7368705bbdace6b3c1f01e5c45f500b88f6b0a99c9583527d713f64831799864",
        HTTP_TERMINAL_DIAGNOSTIC_PATH: "42308bd4e018757006a796ad9278e942ecf54fbbce638d63ecf6b99b0d207cc0",
        HTTP_USER_AGENT_DIAGNOSTIC_PATH: "bc1a8faa3b9797531838efbc2becee03de1cfa3db3229838f424a84ae634b555",
        MRUSTC_DIAGNOSTIC_PATH: "71ad9eb8a296f519088e50df7881a67c4a53c24ad9d9987fcbdbc844b2d5fdf7",
        NETWORK_DIAGNOSTIC_PATH: "2ce20b247bf8ed8e70d4e66620a5d63c6a18324ebf2710ed6b54a5257b4f229b",
        OPENPGP_DIAGNOSTIC_PATH: "16e5702718d36c5ed0db5ef95a353b182e9b243d7a686f38a3883dd421b656ee",
        TCP_CONNECT_DIAGNOSTIC_PATH: "c01b932f709af512e50077ebe18e7f324ce5cb5a9e365655a68c03153acfabc7",
        GNU_MIRROR_DIAGNOSTIC_PATH: "778fabe84e92dde13187ab4bbb2dd8eb7dd887ba6702c2c1bca19dff5fe1f471",
        RUST_MANIFEST_DIAGNOSTIC_PATH: "d74065b712c780a8f9b44e8a4ad5fe94e556893e523345be8c12a1ae77ea86f7",
        "tools/cmd/capture-native-bootstrap-sources/main.go":
            "e4c8dc7d982c601f8a79ca7714725c3e34ed4f980aa3701eba962b1d72b18f16",
        "tools/cmd/capture-native-bootstrap-sources/main_test.go":
            "e13b87846f8da54596f8e4b20a8b7600764d0750192a95f4190f1edef8c709bb",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem": "d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
    }
    for path, digest in expected.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V140 frozen capture source drift: {path}")
    runner = (root / RUNNER_PATH).read_text()
    for fragment in (
        "DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "native-bootstrap-recipe.v19.json",
        RECIPE_SHA256, REGISTRY_ID, DESTINATION_SET_SHA256, INTEL_OUTPUT, AMD_OUTPUT,
        "--recipe-fd=3", "--response-set-fd=8", "--intel-receipt-fd=3", "--receipt-fd=11",
        "SOURCE_CAPTURE_SITES_NOT_INDEPENDENT", "syscall.O_RDONLY|syscall.O_CLOEXEC", "newWriteOnlyOutput",
    ):
        if fragment not in runner:
            raise ValidationFailure(f"V140 launcher semantics drift: {fragment}")
    producer = (root / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
    producer_test = (root / "tools/cmd/capture-native-bootstrap-sources/main_test.go").read_text()
    for fragment in (
        "contract.ValidateExecutableRecipeV19", "allowLegacyGCCSHA1Signature",
        "allowExactBinutilsPostExpirySubkey", "allowExactGNULegacyPostExpiryPrimary",
        GNU_EXPIRED_PRIMARY_AUTHENTICATION_MODE, "httpTerminalIdentityMismatchError",
        'sourceCaptureUserAgent = "Tetra-Native-Source-Capture/1.0"',
        'request.Header.Set("User-Agent", sourceCaptureUserAgent)',
        'fmt.Errorf("source_id=%s: %w", source.sourceID, err)',
        '"OpenPGP signed payload size mismatch: consumed=%d expected=%d"',
        "openPGPSignedPayloadBytes(source, dataObject)",
    ):
        if fragment not in producer:
            raise ValidationFailure(f"V140 producer semantic drift: {fragment}")
    if producer.count("applySourceCaptureHTTPHeaders(request)") != 3:
        raise ValidationFailure("V140 exact user-agent scope drift")
    for fragment in (
        "TestParseActiveCurrentNativeV33Recipe",
        "TestApplySourceCaptureHTTPHeadersUsesExactUserAgent",
        "TestHTTPTerminalIdentityMismatchErrorBindsContextWithoutQuery",
        "TestGNULegacyPostExpiryPrimaryPolicyIsExact",
        "TestBinutilsPostExpirySubkeyPolicyIsExact",
        "TestLegacyGCCSHA1PolicyIsExact",
        "TestOpenPGPSizeFailureReportsSourceAndCounts",
        "TestSignedChannelManifestUsesManifestByteAuthority",
    ):
        if fragment not in producer_test:
            raise ValidationFailure(f"V140 producer regression test drift: {fragment}")
    verifier = (root / "tools/internal/nativebootstrapverify/verify.go").read_text()
    verifier_test = (root / "tools/internal/nativebootstrapverify/verify_test.go").read_text()
    for fragment in (
        'activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V33"',
        "contract.ValidateExecutableRecipeV19", "native-bootstrap-recipe.v18.schema.json",
    ):
        if fragment not in verifier:
            raise ValidationFailure(f"V140 pair verifier semantic drift: {fragment}")
    for fragment in (
        "TestValidateRecipeAcceptsActiveV33Topology",
        "TestValidateRecipeAcceptsHistoricalV28ThroughV32Topologies",
    ):
        if fragment not in verifier_test:
            raise ValidationFailure(f"V140 pair verifier regression test drift: {fragment}")
    failure = json.loads((root / V133_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[15]
        or failure.get("capture_attempt_id") != "7bfa0c8c97562086d62876442d0d439bd2e7ae76c2f70be90b3f5e2c10e62c6c"
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("failure_message") != "WebPKI VCS identity missing: peeled_commit"
        or failure.get("source_id") != "SL-MRUSTC-0_12_0"
        or failure.get("missing_vcs_fields") != ["peeled_commit", "tree"]
        or failure.get("network_capture_started") is not True
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 V133 failed attempt evidence drift")
    diagnostic = json.loads((root / MRUSTC_DIAGNOSTIC_PATH).read_bytes())
    git_preimage = diagnostic.get("root_cause", {}).get("git_object_preimage", {})
    predecessor_row = diagnostic.get("root_cause", {}).get("predecessor_row", {})
    if (
        diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or predecessor_row.get("source_id") != "SL-MRUSTC-0_12_0"
        or predecessor_row.get("peeled_commit") != ""
        or predecessor_row.get("tree") != ""
        or git_preimage.get("commit_rehash") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca"
        or git_preimage.get("tree_rehash") != "7a2135bf0768053832312e17c2568005f61d9dec"
        or diagnostic.get("selected_successor", {}).get("acquisition_change") != "BIND_MRUSTC_PEELED_COMMIT_AND_TREE_ONLY"
        or diagnostic.get("network_read_performed") is not False
        or diagnostic.get("qualification_evidence") is not False
        or diagnostic.get("promotion_evidence") is not False
        or diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 MRustC VCS diagnostic drift")
    failure = json.loads((root / V134_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[16]
        or failure.get("capture_attempt_id") != "0402ad3fdc6d89a25031b2673882769263dcdc83baaee3b5d7f39538c4d52940"
        or failure.get("capture_receipt_id") != "80119b449dcb17b37ced087f4653a9ac2ce67bee84b8b739eeb686681ed793c9"
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("analyzed_failure_kind") != "TCP_READ_CONNECTION_TIMEOUT"
        or failure.get("failure_message") != "read tcp <local-endpoint>->209.51.188.20:443: read: connection timed out"
        or failure.get("source_id") is not None
        or failure.get("source_identity_observed") is not False
        or failure.get("source_object_identity_emitted") is not False
        or failure.get("raw_local_endpoint") != "SANITIZED_NOT_STORED"
        or failure.get("run_log_sha256") != "7d81224031c7975062d42d134bb362e635518c81b5819fd8debd0cdba62dd976"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 V134 failed attempt evidence drift")
    network_diagnostic = json.loads((root / NETWORK_DIAGNOSTIC_PATH).read_bytes())
    observed = network_diagnostic.get("observed_failure", {})
    transport = network_diagnostic.get("transport_analysis", {})
    identity = network_diagnostic.get("identity_analysis", {})
    selected = network_diagnostic.get("selected_successor", {})
    if (
        network_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("actual_capture_failure_class") != "SOURCE_SIGNATURE_INVALID"
        or observed.get("analyzed_failure_kind") != "TCP_READ_CONNECTION_TIMEOUT"
        or observed.get("failed_attempt_sha256") != "fc1f135008b9976243f596c624a0fd7ecee6d90a5edd04a55b53a1eaac7f78db"
        or transport.get("connection_established") is not True
        or transport.get("connection_established_is_inference") is not True
        or transport.get("local_endpoint") != "SANITIZED_NOT_STORED"
        or transport.get("source_host_identity_claimed") is not False
        or identity.get("acquisition_identity_failure_observed") is not False
        or identity.get("source_id") is not None
        or selected.get("native_authority_change") != "NONE_KEEP_V32"
        or selected.get("transport_policy_change") != "NONE"
        or selected.get("receipt_policy") != "FRESH_EXTERNAL_RECEIPT_REQUIRED"
        or network_diagnostic.get("network_read_performed") is not False
        or network_diagnostic.get("qualification_evidence") is not False
        or network_diagnostic.get("promotion_evidence") is not False
        or network_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 transient-network diagnostic drift")
    failure = json.loads((root / V135_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[17]
        or failure.get("capture_attempt_id")
        != "0402ad3fdc6d89a25031b2673882769263dcdc83baaee3b5d7f39538c4d52940"
        or failure.get("capture_receipt_id")
        != "b7ee10d28ff1ee54752231d00699b48e3b89ad31d6061761de6e7cdf125071b2"
        or failure.get("failure_class") != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or failure.get("analyzed_failure_kind")
        != "OPENPGP_SIGNED_PAYLOAD_SIZE_MISMATCH"
        or failure.get("failure_message") != "OpenPGP signed payload size mismatch"
        or failure.get("source_id") is not None
        or failure.get("source_identity_observed") is not False
        or failure.get("source_object_identity_emitted") is not False
        or failure.get("run_log_sha256")
        != "1c931050210600cbea0d9f3043562419a4b14fc1039d6a0338e4e51658bb7988"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 V135 failed attempt evidence drift")
    openpgp_diagnostic = json.loads((root / OPENPGP_DIAGNOSTIC_PATH).read_bytes())
    observed = openpgp_diagnostic.get("observed_failure", {})
    analysis = openpgp_diagnostic.get("analysis", {})
    change = openpgp_diagnostic.get("producer_change", {})
    selected = openpgp_diagnostic.get("selected_successor", {})
    if (
        openpgp_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("actual_capture_failure_class")
        != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or observed.get("analyzed_failure_kind")
        != "OPENPGP_SIGNED_PAYLOAD_SIZE_MISMATCH"
        or observed.get("source_id") is not None
        or analysis.get("observed_failure_is_sufficient_for_safe_size_repair")
        is not False
        or analysis.get("selected_diagnostic_change")
        != "EMIT_SOURCE_ID_AND_CONSUMED_EXPECTED_SIGNED_PAYLOAD_BYTES"
        or change.get("acceptance_semantics") != "UNCHANGED_FAIL_CLOSED"
        or change.get("after_source_sha256")
        != "1e43a72c0adf2e28b7074e546e76315ce19db6ddffa4e8537a8fe36ccb534a02"
        or change.get("regression_test")
        != "TestOpenPGPSizeFailureReportsSourceAndCounts"
        or selected.get("native_authority_change") != "NONE_KEEP_V32"
        or selected.get("recipe_change") != "NONE_KEEP_V18"
        or selected.get("command_registry_change") != "NONE_KEEP_V17"
        or selected.get("receipt_policy") != "FRESH_EXTERNAL_RECEIPT_REQUIRED"
        or openpgp_diagnostic.get("network_read_performed") is not False
        or openpgp_diagnostic.get("qualification_evidence") is not False
        or openpgp_diagnostic.get("promotion_evidence") is not False
        or openpgp_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 OpenPGP payload-size diagnostic drift")
    failure = json.loads((root / V138_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[20]
        or failure.get("authority_generation") != "product-orchestration-v138"
        or failure.get("authority_manifest_sha256")
        != "c896906e02f26d44957eb76b0e2db7943a0228f15047fbad06e0fe9ee11f6a15"
        or failure.get("source_commit") != "af1985b54de06a777b7c7361119ea0208b104267"
        or failure.get("capability_receipt_id")
        != "20ec278af8cafaafbd8edd990f0a5bec98cc02b1a3981f6b8296ca89e7934e87"
        or failure.get("capability_receipt_sha256")
        != "cc9007f26140ebb35f0f8699a99e0093d2015f91754987aea4a122abdbd5847d"
        or failure.get("issuance_evidence_id")
        != "0103b3043a3fa45c4ea20221a5768873785ec98f76969cde5861f3fa042ba972"
        or failure.get("issuance_evidence_sha256")
        != "647a05928b9f868b572f2062d1de52894d2456f293809ceb736dd3675d38bafc"
        or failure.get("capture_attempt_id")
        != "69c6ed4c8f84ee8c723baac1ec78c31f00f5e8285b5c3b3d468bd993a33c2b41"
        or failure.get("capture_receipt_id")
        != "d04aac8fe0eb9af4837387abf3775612c6b47625ee7443ba5325ad3f0936cafd"
        or failure.get("capture_receipt_sha256")
        != "76c23ebf54b251ae08aa02607dbc90a5b0e0478be53ae68754beefa40573e380"
        or failure.get("failure_class") != "SOURCE_SIGNATURE_INVALID"
        or failure.get("analyzed_failure_kind") != "TCP_CONNECT_IO_TIMEOUT"
        or failure.get("failure_message")
        != 'Get "https://ftp.gnu.org/gnu/gcc/gcc-16.1.0/gcc-16.1.0.tar.xz": '
        "dial tcp 209.51.188.20:443: i/o timeout"
        or failure.get("source_id") is not None
        or failure.get("inferred_recipe_source_id") != "SL-GCC-16_1"
        or failure.get("source_identity_inferred_from_exact_recipe_url") is not True
        or failure.get("source_identity_observed") is not False
        or failure.get("source_object_identity_emitted") is not False
        or failure.get("dns_resolution_completed") is not True
        or failure.get("dns_resolution_completed_is_inference") is not True
        or failure.get("transport_connection_established") is not False
        or failure.get("http_request_completed") is not False
        or failure.get("observed_remote_endpoint") != "209.51.188.20:443"
        or failure.get("exit_status_evidence")
        != "DIRECT_TOOL_EXIT_AND_STATUS_FILE_AND_FAILURE_RECEIPT"
        or failure.get("run_log_sha256")
        != "e1e6fca4f3f4af75c402ec4cf3fc07a1647717c44452f732e29795960dc1e7c0"
        or failure.get("run_log_bytes") != 289
        or failure.get("run_status_file_sha256")
        != "4355a46b19d348dc2f57c046f8ef63d4538ebb936000f3c9ee954a27460dd865"
        or failure.get("run_status_file_bytes") != 2
        or failure.get("diagnostic_bytes") != 182
        or failure.get("diagnostic_sha256")
        != "27d5636afdc0cb8a978100772034fd01796a9784b7567a2761e3ba2241caef57"
        or failure.get("observed_start_utc") != "2026-08-27T21:58:50.402526731Z"
        or failure.get("observed_end_utc") != "2026-08-27T21:59:39.563419450Z"
        or failure.get("producer_sha256")
        != "0bc638f0030c699da7cde6b585d8249e7fd0bd38aad9b2cbaa92bfb487bf0851"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 V138 failed attempt evidence drift")
    failure = json.loads((root / V139_FAILURE_PATH).read_bytes())
    if (
        failure.get("capability_receipt_attempt_id") != CONSUMED_ATTEMPT_IDS[21]
        or failure.get("authority_generation") != "product-orchestration-v139"
        or failure.get("authority_manifest_sha256") != V139_POINTER_SHA256
        or failure.get("source_commit") != V139_SOURCE_COMMIT
        or failure.get("capability_receipt_id")
        != "ee6837d74adb65154c28fbd544f61e719b2df9a1c7b69cf125eae9efdd2d01d8"
        or failure.get("capability_receipt_sha256")
        != "961365d8022fee20c715fbc26ee9c50d66e2f915c221342802389c645e77391c"
        or failure.get("issuance_evidence_id")
        != "cd860aa94b93517474b6f5b12cc9b8666e9fcaaae420da78f4640cfbf0d9d923"
        or failure.get("issuance_evidence_sha256")
        != "812835e0d9fa4b821cb69cb6c4146553a30345f723ad390fd8d09de8725fc32b"
        or failure.get("capture_attempt_id")
        != "c935dc6135329342804439f1c56007039c762e51166823422acf16b4465c7566"
        or failure.get("capture_receipt_id")
        != "92d37003009b639144a3a0b3bde03ceb279737b95162fad05ae59b0dfb018525"
        or failure.get("capture_receipt_sha256")
        != "8a3170931c3c3aff17ef994c2c055569a4009fc9480779cf13169c922f53a9ec"
        or failure.get("failure_class") != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or failure.get("analyzed_failure_kind")
        != "OPENPGP_SIGNED_CHANNEL_MANIFEST_SIZE_BINDING_MISMATCH"
        or failure.get("failure_message")
        != "source_id=SL-RUST-1_90_0: OpenPGP signed payload size mismatch: consumed=948974 expected=272348992"
        or failure.get("source_id") != "SL-RUST-1_90_0"
        or failure.get("source_identity_observed") is not True
        or failure.get("network_capture_started") is not True
        or failure.get("exit_status_evidence")
        != "FAILURE_RECEIPT_AND_LAUNCHER_LOG_OUTER_STATUS_HANDLER_FAILED"
        or failure.get("outer_shell_error") != "zsh:4: read-only variable: status"
        or failure.get("run_status_file_reconstructed") is not True
        or failure.get("run_log_sha256")
        != "e756712fb8099356b16e56e98295ab53bb0c3fd1fa4c1af17de40a03112dcd15"
        or failure.get("run_status_file_sha256")
        != "4355a46b19d348dc2f57c046f8ef63d4538ebb936000f3c9ee954a27460dd865"
        or failure.get("outer_shell_log_sha256")
        != "379ed74d906f74188229d6ef2e11c86e57ea10f047d7655463c7891ea4fea05b"
        or failure.get("run_evidence_manifest_sha256")
        != "5c69cdc0f335d9a1545610f19394cadeae573ed203273e815105a463714c8d16"
        or failure.get("receipt_consumed") is not True
        or failure.get("retry_performed") is not False
        or failure.get("http_response_set_bytes") != 0
        or failure.get("cas_regular_file_count") != 0
        or failure.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 V139 failed attempt evidence drift")
    tcp_diagnostic = json.loads((root / TCP_CONNECT_DIAGNOSTIC_PATH).read_bytes())
    observed = tcp_diagnostic.get("observed_failure", {})
    identity = tcp_diagnostic.get("identity_analysis", {})
    transport = tcp_diagnostic.get("transport_analysis", {})
    selected = tcp_diagnostic.get("selected_successor", {})
    if (
        tcp_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("actual_capture_failure_class") != "SOURCE_SIGNATURE_INVALID"
        or observed.get("analyzed_failure_kind") != "TCP_CONNECT_IO_TIMEOUT"
        or observed.get("failed_attempt_sha256")
        != "61773fc873140acd6957ed58e7107d1ff4a2b0d76ba6fd2c0b86ebd089651df6"
        or identity.get("acquisition_identity_failure_observed") is not False
        or identity.get("inferred_recipe_source_id") != "SL-GCC-16_1"
        or identity.get("source_identity_inference_only") is not True
        or identity.get("source_id_emitted") is not None
        or transport.get("connection_established") is not False
        or transport.get("connection_established_is_inference") is not True
        or transport.get("dns_resolution_completed") is not True
        or transport.get("dns_resolution_completed_is_inference") is not True
        or transport.get("http_request_completed") is not False
        or transport.get("remote_endpoint") != "209.51.188.20:443"
        or transport.get("source_identity_inferred_from_exact_recipe_url") is not True
        or selected.get("native_authority_change") != "NONE_KEEP_V32"
        or selected.get("transport_policy_change") != "NONE"
        or selected.get("openpgp_payload_size_diagnostic_change")
        != "NONE_KEEP_V136_SOURCE_AND_SIZE_CONTEXT"
        or selected.get("receipt_policy") != "FRESH_EXTERNAL_RECEIPT_REQUIRED"
        or tcp_diagnostic.get("network_read_performed") is not False
        or tcp_diagnostic.get("qualification_evidence") is not False
        or tcp_diagnostic.get("promotion_evidence") is not False
        or tcp_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 TCP connect-timeout diagnostic drift")
    mirror_diagnostic = json.loads((root / GNU_MIRROR_DIAGNOSTIC_PATH).read_bytes())
    mirror_selected = mirror_diagnostic.get("selected_successor", {})
    mirror_observations = mirror_diagnostic.get("observations", {})
    if (
        mirror_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or mirror_diagnostic.get("network_read_performed") is not True
        or mirror_diagnostic.get("qualification_evidence") is not False
        or mirror_diagnostic.get("promotion_evidence") is not False
        or mirror_diagnostic.get("external_upload_performed") is not False
        or mirror_observations.get("ftp_gnu_org", {}).get("pinned_https_probe", {}).get("result")
        != "TCP_CONNECT_TIMEOUT"
        or mirror_observations.get("sunsite_icm_edu_pl", {}).get("exact_gcc_head_status") != 200
        or mirror_selected.get("authority") != "NATIVE_V33_RECIPE_V19"
        or set(mirror_selected.get("gnu_literal_source_ids", []))
        != {"SL-GCC-16_1", "SL-BINUTILS-2_46_1", "SL-GMP-6_3", "SL-MPFR-4_2_2", "SL-MPC-1_3_1"}
        or mirror_selected.get("retry_policy") != "EXACTLY_ONE_V139_ATTEMPT"
    ):
        raise ValidationFailure("V140 GNU mirror diagnostic drift")
    rust_diagnostic = json.loads((root / RUST_MANIFEST_DIAGNOSTIC_PATH).read_bytes())
    observed = rust_diagnostic.get("observed_failure", {})
    root_cause = rust_diagnostic.get("root_cause", {})
    repair = rust_diagnostic.get("selected_repair", {})
    if (
        rust_diagnostic.get("purpose") != "REPAIR_DIAGNOSIS_ONLY"
        or observed.get("actual_capture_failure_class")
        != "SOURCE_ARTIFACT_SIZE_MISMATCH"
        or observed.get("capture_attempt_id")
        != "c935dc6135329342804439f1c56007039c762e51166823422acf16b4465c7566"
        or observed.get("source_id") != "SL-RUST-1_90_0"
        or observed.get("consumed_bytes") != 948974
        or observed.get("expected_bytes_used") != 272348992
        or observed.get("receipt_consumed") is not True
        or observed.get("retry_performed") is not False
        or root_cause.get("authentication_mode")
        != "OPENPGP_SIGNED_CHANNEL_MANIFEST_PLUS_SOURCE_SHA256_V1"
        or root_cause.get("authentication_data_object")
        != "AUTH-RUST-1900-MANIFEST"
        or root_cause.get("authentication_data_object_kind") != "MANIFEST"
        or root_cause.get("authentication_data_object_bytes") != 948974
        or root_cause.get("source_archive_expected_bytes") != 272348992
        or root_cause.get("defect")
        != "EXPECTED_SIGNED_BYTES_BOUND_TO_SOURCE_ARCHIVE_INSTEAD_OF_SELECTED_MANIFEST_DATA_OBJECT"
        or repair.get("scope") != "PRODUCER_SIZE_BINDING_ONLY"
        or repair.get("expected_signed_bytes")
        != "SELECTED_AUTHENTICATION_DATA_OBJECT_BYTES_FOR_SIGNED_CHANNEL_MANIFEST"
        or repair.get("acceptance_semantics") != "UNCHANGED_FAIL_CLOSED"
        or repair.get("receipt_policy") != "NO_SECOND_V139_ATTEMPT"
        or rust_diagnostic.get("network_read_performed") is not False
        or rust_diagnostic.get("qualification_evidence") is not False
        or rust_diagnostic.get("promotion_evidence") is not False
        or rust_diagnostic.get("external_upload_performed") is not False
    ):
        raise ValidationFailure("V140 Rust signed-manifest diagnostic drift")
    recipe = json.loads((root / RECIPE_PATH).read_bytes())
    registry = json.loads((root / REGISTRY_PATH).read_bytes())
    predecessor_recipe = json.loads((root / "docs/release/v1_0/native-bootstrap-recipe.v18.json").read_bytes())
    predecessor_registry = json.loads((root / "docs/release/v1_0/native-command-source-registry.v17.json").read_bytes())
    if recipe.get("recipe_id") != RECIPE_ID or registry.get("registry_id") != REGISTRY_ID:
        raise ValidationFailure("V140 recipe or command-registry identity drift")
    changed_sources = [
        current["source_id"]
        for prior, current in zip(
            predecessor_recipe["acquisition_plan"]["literal_rows"],
            recipe["acquisition_plan"]["literal_rows"], strict=True,
        )
        if prior != current
    ]
    if set(changed_sources) != {
        "SL-GCC-16_1", "SL-BINUTILS-2_46_1", "SL-GMP-6_3",
        "SL-MPFR-4_2_2", "SL-MPC-1_3_1",
    }:
        raise ValidationFailure("V140 acquisition changed outside the five GNU rows")
    mrustc = next(row for row in recipe["acquisition_plan"]["literal_rows"] if row["source_id"] == "SL-MRUSTC-0_12_0")
    if mrustc.get("vcs_ref") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca" or mrustc.get("peeled_commit") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca" or mrustc.get("tree") != "7a2135bf0768053832312e17c2568005f61d9dec":
        raise ValidationFailure("V140 MRustC VCS identity drift")
    if recipe["acquisition_plan"]["derivation_rules"] != predecessor_recipe["acquisition_plan"]["derivation_rules"]:
        raise ValidationFailure("V140 derivation identity drift")
    for key in ("command_rows", "test_rows", "lane_rows"):
        if recipe[key] != predecessor_recipe[key]:
            raise ValidationFailure(f"V140 executable topology drift: {key}")
    changed = [
        current["ordinal"]
        for prior, current in zip(predecessor_registry["rows"], registry["rows"], strict=True)
        if prior != current
    ]
    if changed != [2, 14]:
        raise ValidationFailure("V140 command registry changed outside capture consumers")
    for ordinal in changed:
        roles = {
            item["schema_role"]
            for collection in ("inputs", "outputs")
            for item in registry["rows"][ordinal][collection]
            if item["object_kind"] == "RECIPE"
        }
        if roles != {"native-bootstrap-recipe.v19"}:
            raise ValidationFailure("V140 capture consumer recipe role drift")

def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    generation = _replace(copy.deepcopy(load_v139_generation(root)))
    _set_generation_identity(generation); _repair_task_contract(generation); _repair_capability(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0: raise ValidationFailure("V140 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v141", "generation": "product-orchestration-v140",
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
        "authority_repair_current_task_capture_authorized": False,
        "authority_repair_future_separate_authority_required": True,
        "predecessor_authority_sha256": V139_POINTER_SHA256, "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V140_GENERATION_CACHE, _V140_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V140_GENERATION_CACHE is None or _V140_GENERATION_ROOT != root:
        _V140_GENERATION_CACHE, _V140_GENERATION_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V140_GENERATION_CACHE)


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
        if commands[command_id]["argv"] != argv: raise ValidationFailure(f"V140 {command_id} repair drift")
    if commands["V1-000A.tdd.1"]["environment_refs"] != ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"] or commands["V1-000A.tdd.2"]["environment_refs"] != ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"] or commands["V1-000A.tdd.3"]["environment_refs"]:
        raise ValidationFailure("V140 capture environment binding drift")
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != FOCUSED or "any consumed HOST_I receipt" not in detail["forbidden"] or "V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32" not in detail["done"]:
        raise ValidationFailure("V140 V1-000A task detail drift")
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if capability["kind"] != "two-site-fd-only-literal-source-capture" or "no proxy" not in capability["dispatch_requirement"] or capability["receipt_binding"] != ["site_id", "independence_domain", "destination_set_sha256", "recipe_id", "command_registry_id", "network_policy", "credential_absence_proof", "repository_absence_proof", "single_dns_resolution"]:
        raise ValidationFailure("V140 source-capture capability repair drift")
    transition = generation["transition_policy"]
    if transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE or transition.get("authority_repair_root_phase_ids") != list(SOURCE_PHASE_IDS) or transition.get("authority_repair_waiting_external_capability_ids") != [CAPABILITY_ID] or transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS or transition.get("authority_repair_fresh_receipt_required") is not True or transition.get("authority_repair_current_task_capture_authorized") is not False or transition.get("authority_repair_future_separate_authority_required") is not True:
        raise ValidationFailure("V140 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues: raise ValidationFailure("V140 selector identity mismatch: " + ", ".join(selector_issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches: raise ValidationFailure("V140 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation); _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]: raise ValidationFailure(f"V140 {key} digest closure drift")
    predecessor = load_v139_generation(ROOT)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V140 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v139_snapshot(root)
    if generation.get("generation") != "product-orchestration-v140": raise ValidationFailure("V140 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v140", "task_io": "tetra.v1.roadmap.task-io.v140",
        "capabilities": "tetra.v1.external-capabilities.v136",
        "evidence": "tetra.v1.roadmap.evidence-contracts.v136",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v140", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v140",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v136",
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema or generation[key].get("generation") != "product-orchestration-v140":
            raise ValidationFailure(f"V140 {key} identity mismatch")
    _validate_repair(root, generation); _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"]); invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if invalidation.get("schema") != "tetra.v1.invalidation-graph.v141" or invalidation.get("phase_nodes") != nodes or invalidation.get("phase_edges") != edges or invalidation.get("phase_topological_order") != order or invalidation.get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V140 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    if scoped.get("schema") != SCOPED_SCHEMA or scoped.get("generation") != "product-orchestration-v140" or scoped.get("task_case_manifests") != [scoped_manifest]:
        raise ValidationFailure("V140 scoped proof registry drift")
    if generation != _build_generation(root): raise ValidationFailure("V140 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V140 Rust signed-manifest size recovery\n\n"
        "V140 preserves immutable V139 and all twenty-two consumed HOST_I attempts.\n"
        "The V139 Intel attempt passed the prior GNU TCP blocker and reached Rust.\n"
        "The producer compared the 948,974-byte signed channel manifest with the\n"
        "272,348,992-byte source archive authority. V140 binds the signed payload count\n"
        "to the selected MANIFEST authentication object. Native V33, recipe V19, registry\n"
        "V18, output roots, transport policy and fail-closed acceptance stay unchanged.\n"
        "No second capture is authorized in this task. A future capture needs separate\n"
        "authority and a fresh receipt. AMD waits for Intel success.\n"
        "No external publication is authorized.\n"
    )

def _render_outputs(root: Path) -> dict[str, bytes]:
    generation = _build_generation(root); validate_generation(root, generation); values: dict[str, bytes] = {}
    keys = ("task_graph", "task_io", "capabilities", "evidence", "proof_modules", "proof_cases", "invalidation", "coverage", "local_output_catalog")
    for index, key in enumerate(keys): values[OUTPUT_ORDER[index]] = _json_bytes(generation[key], canonical=True)
    registry_paths = [*OUTPUT_ORDER, *SOURCE_PATHS]
    values[OUTPUT_ORDER[9]] = _json_bytes({
        "schema": "tetra.v1.roadmap-authority-registry.v140", "generation": "product-orchestration-v140", "active_pointer": ACTIVE_POINTER,
        "entries": [{"path": path, "kind": "FILE", "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"} for path in registry_paths],
    }, canonical=True)
    output_rows = [{"task_id": row["task_id"], "locator": row["locator"], "availability_phase": row["availability_phase"], "owner": row["task_id"]} for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({"schema": "tetra.v1.roadmap.output-content-registry.v136", "generation": "product-orchestration-v140", "rows": output_rows, "row_count": len(output_rows)}, canonical=True)
    values[OUTPUT_ORDER[12]] = _appendix().encode(); values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"], canonical=True)
    source_rows = [{"path": path, "bytes_u64": str((root / path).stat().st_size), "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest()} for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({"schema": "tetra.v1.roadmap.generation-closure.v135", "generation": "product-orchestration-v140", "members": closure_members, "member_count": len(closure_members), "source_rows": source_rows, "source_row_count": len(source_rows)}, canonical=True)
    content_rows = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(b"tetra-product-orchestration-v140\0" + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v140", "manifest_version": 140,
        "generation": "product-orchestration-v140", "active": True,
        "predecessor": {"path": V139_POINTER, "sha256": V139_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
        "native_authority": generation["native_authority"], "content_rows": content_rows, "content_row_count": len(content_rows),
        "source_rows": source_rows, "source_row_count": len(source_rows), "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST", "transition_policy": generation["transition_policy"], "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER: raise ValidationFailure("partial or reordered V140 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]: continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True): raise ValidationFailure(f"noncanonical V140 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {"path": path, "bytes_u64": str(len(outputs[path])), "sha256": hashlib.sha256(outputs[path]).hexdigest()}:
            raise ValidationFailure(f"mixed or stale V140 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {"path": path, "bytes_u64": str(len(payload)), "sha256": hashlib.sha256(payload).hexdigest()}:
            raise ValidationFailure(f"V140 renderer source binding drift: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True); outputs = _render_outputs(root); _validate_output_bytes(root, outputs)
    output_count = len(outputs); generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("authoritative V140 successor differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists(): raise ValidationFailure("pending V140 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v140-stage-", dir=root)); backups = stage / "backups"; backups.mkdir(); published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path; target.parent.mkdir(parents=True, exist_ok=True); target.write_bytes(data)
        journal.write_bytes(_json_bytes({"schema": "tetra.v1.product-orchestration-transaction.v1", "state": "PREPARED", "output_order": list(OUTPUT_ORDER), "active_pointer": ACTIVE_POINTER}, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists(): shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True); os.replace(stage / "outputs" / path, destination); published.append(path)
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("published V140 member differs: " + ", ".join(stale))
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
    parser = argparse.ArgumentParser(
        description="Product Orchestration V140 Rust signed-manifest size recovery authority renderer"
    )
    modes = parser.add_mutually_exclusive_group(); modes.add_argument("--check", action="store_true"); modes.add_argument("--write", action="store_true"); modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try: result = write_contract_sources(ROOT) if options.write_contracts else run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v140: {error}", file=os.sys.stderr); return 1
    print(json.dumps(result, sort_keys=True)); return 0


if __name__ == "__main__": raise SystemExit(main())
