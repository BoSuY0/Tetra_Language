#!/usr/bin/env python3
"""Render V134 with a complete MRustC VCS identity."""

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
    """The V134 successor is partial, stale, or authority-incompatible."""


ROOT = Path(__file__).resolve().parents[3]
V133_MODULE_PATH = ROOT / "scripts/release/v1_0/product_orchestration_v133.py"
V133_POINTER = "docs/contracts/release/v1-authority-manifest.v133.json"
V133_POINTER_SHA256 = "5569ba58a3c624a5ab200841c5898316ab83e1d5badff2dc76acf730fa2d77c7"
V133_SOURCE_COMMIT = "fc3c13d1e71907341a4e48f07942d3d7093e3a90"
SUCCESSOR_PATH = (
    "docs/architecture/"
    "native_source_capture_mrustc_vcs_identity_repair_authority_successor_v1.md"
)
NATIVE_AUTHORITY_PATH = "docs/architecture/native_toolchain_capsule_v32.md"
NATIVE_AUTHORITY_SHA256 = "7ee3c018aaadbb5eb5801374b72218b832c39769e95840d2b5a991e16ff1040b"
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
CAPABILITY_ID = "CAP-NATIVE-SOURCE-CAPTURE-V1"
PREDECESSOR_INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v31/source-intel"
PREDECESSOR_AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v31/source-amd"
INTEL_OUTPUT = "reports/v1_0/provenance/native-toolchain-v32/source-intel"
AMD_OUTPUT = "reports/v1_0/provenance/native-toolchain-v32/source-amd"
RECIPE_PATH = "docs/release/v1_0/native-bootstrap-recipe.v18.json"
RECIPE_SHA256 = "c982155a3be6f8d97d554c75e85651251ff6db2ee11bcc0e1d2ce7f52a5f86c2"
RECIPE_ID = "ca2cbac1df6185f7cf288a7fc420b50970ea163eb121509cdc77cd4477033d55"
REGISTRY_PATH = "docs/release/v1_0/native-command-source-registry.v17.json"
REGISTRY_SHA256 = "588b2c67fa8d4064dbf35cd12fc79ae771e54d47bfd18b9b3a993d071b7538cb"
REGISTRY_ID = "7ede2409cc4dee1d5d3163e81b63bc3c3ddb0dc7a13d39d3de08eff2c1793599"
DESTINATION_SET_SHA256 = "f353ab46d7a2c6b7e10c38551f8f80fb0f5c3c65ac2764226b66ac21cc0b64a1"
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
]
SOURCE_PHASE_IDS = ("V1-000A#evidence",)
SOURCE_PHASE_ID = SOURCE_PHASE_IDS[0]
NEXT_READY_PHASE = SOURCE_PHASE_ID
TASK_ID = "V1-000A"
SCOPED_SCHEMA = "tetra.v1.roadmap.proof-cases.v134"
GLOBAL_SCHEMA = "tetra.v1.roadmap.proof-case-manifest.v134"


def _load_v133_module():
    spec = importlib.util.spec_from_file_location(
        "tetra_product_orchestration_v133_for_v134", V133_MODULE_PATH
    )
    if spec is None or spec.loader is None:
        raise ValidationFailure("Product Orchestration V133 renderer is unavailable")
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


_V133 = _load_v133_module()
_BASE = _V133._BASE
_PHASE_PROJECTION = _V133._PHASE_PROJECTION
_DESCENDANTS = _V133._DESCENDANTS
V133_OUTPUT_ORDER = _V133.OUTPUT_ORDER
OUTPUT_ORDER = (
    "docs/contracts/release/v1-roadmap-task-graph.v134.json",
    "docs/contracts/release/v1-roadmap-task-io.v134.json",
    "docs/contracts/release/v1-external-capabilities.v131.json",
    "docs/contracts/release/v1-roadmap-evidence-contracts.v131.json",
    "docs/contracts/release/v1-roadmap-proof-modules.v134.json",
    "docs/contracts/release/v1-roadmap-proof-cases.v134.json",
    "docs/contracts/release/v1-roadmap-invalidation-dag.v135.json",
    "docs/contracts/release/v1-roadmap-coverage.v134.json",
    "docs/contracts/release/v1-roadmap-local-output-catalog.v131.json",
    "docs/contracts/release/v1-roadmap-authority-registry.v134.json",
    "docs/contracts/release/v1-roadmap-output-content-registry.v131.json",
    "docs/contracts/release/v1-roadmap-generation-closure.v130.json",
    "docs/plans/2026-08-27-tetra-v1-product-orchestration-v134-native-source-capture-mrustc-vcs-identity-repair-authority-successor.md",
    "docs/contracts/release/v1-roadmap-proof-cases-v1-023i.v134.json",
    "docs/contracts/release/v1-authority-manifest.v134.json",
)
ACTIVE_POINTER = OUTPUT_ORDER[-1]
SCOPED_PROOF_CASES_PATH = OUTPUT_ORDER[13]
V133_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v133_native_source_capture_http_user_agent_authority_successor_test.py"
)
V134_TEST_PATH = (
    "tools/scriptstest/release_v10/"
    "product_orchestration_v134_native_source_capture_mrustc_vcs_identity_authority_successor_test.py"
)
SOURCE_PATHS = tuple(sorted((
    V133_POINTER,
    "scripts/release/v1_0/product_orchestration_v133.py",
    "scripts/release/v1_0/validate-v1-roadmap-v133.py",
    V133_TEST_PATH,
    "scripts/release/v1_0/product_orchestration_v134.py",
    "scripts/release/v1_0/validate-v1-roadmap-v134.py",
    V134_TEST_PATH,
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
    "tools/internal/nativebootstrapcontract/contract.go",
    "tools/internal/nativebootstrapcontract/contract_test.go",
    "tools/internal/nativebootstrapcontract/identity-registry.json",
    "tools/internal/nativebootstrapcontract/recipe.go",
    "tools/internal/nativebootstrapverify/plan_algorithms.go",
    "tools/internal/nativebootstrapverify/plan_replay.go",
    "tools/internal/nativebootstrapverify/verify.go",
    "tools/internal/nativebootstrapverify/verify_test.go",
)))
_PATH_REPLACEMENTS = dict(zip(V133_OUTPUT_ORDER, OUTPUT_ORDER, strict=True))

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

REPAIR_ROWS_SHA256 = "279181e355d5e55829701480bb626d0b1cd6e86f00dec58b14523819ed402816"
SOURCE_PATH_SET_SHA256 = "8a05a0afedf61fb0ec9875ead3dcd92886a47e96fbbf5d6928d890cf2f4f9348"
JOURNAL = ".product-orchestration-v134-transaction.json"
_V133_GENERATION_CACHE: dict[str, Any] | None = None
_V133_GENERATION_ROOT: Path | None = None
_V134_GENERATION_CACHE: dict[str, Any] | None = None
_V134_GENERATION_ROOT: Path | None = None


def _json_bytes(value: Any, *, canonical: bool = False) -> bytes:
    return _V133._json_bytes(value, canonical=canonical)


def _matches_output(path: Path, expected: bytes) -> bool:
    return path.is_file() and path.read_bytes() == expected


def _constant_digest(value: Any) -> str:
    return hashlib.sha256(json.dumps(value, ensure_ascii=False, separators=(",", ":"), sort_keys=True).encode()).hexdigest()


def _repair_rows() -> tuple[tuple[str, str, str, str], ...]:
    rows = (
        (TASK_ID, "acquisition_identity", "V31_MRUSTC_VCS_INCOMPLETE", "V32_MRUSTC_COMMIT_TREE_BOUND"),
        (TASK_ID, "capture_consumer_schema_role", "RECIPE_V17", "RECIPE_V18"),
        (TASK_ID, "failed_attempt_receipt", "FIFTEEN_CONSUMED", "SIXTEEN_CONSUMED_AND_FORBIDDEN"),
        (TASK_ID, "http_user_agent", "TETRA_NATIVE_SOURCE_CAPTURE_V1_EXACT", "UNCHANGED_EXACT"),
        (TASK_ID, "latest_failure", "SOURCEFORGE_REJECTED_GO_DEFAULT_USER_AGENT", "MRUSTC_VCS_IDENTITY_MISSING"),
        (TASK_ID, "mrustc_vcs_identity", "PEELED_COMMIT_AND_TREE_EMPTY", "FROZEN_COMMIT_AND_TREE_BOUND"),
        (TASK_ID, "output_roots", "NATIVE_TOOLCHAIN_V31", "NATIVE_TOOLCHAIN_V32"),
        (TASK_ID, "pair_verifier_authority", "V27_ACTIVE_V28_V31_ABSENT", "V32_ACTIVE_V28_V31_HISTORICAL"),
        (TASK_ID, "recipe_registry_destination", "V31_RECIPE_V17_REGISTRY_V16", "V32_RECIPE_V18_REGISTRY_V17"),
        (TASK_ID, "recovery_authority", "V133_RETRY", "V134_FRESH_RECEIPT_GENERATION"),
        (TASK_ID, "terminal_acceptance_policy", "FAIL_CLOSED", "UNCHANGED_FAIL_CLOSED"),
    )
    return tuple(sorted(rows))


REPAIR_ROWS = _repair_rows()


def _repair_rows_digest() -> str:
    return hashlib.sha256("".join("\t".join(row) + "\n" for row in REPAIR_ROWS).encode()).hexdigest()


def _path_set_digest() -> str:
    return hashlib.sha256("".join(path + "\n" for path in SOURCE_PATHS).encode()).hexdigest()


def _source_content_set_digest(root: Path) -> str:
    digest = hashlib.sha256(b"tetra-v134-source-content-set\0")
    for path in SOURCE_PATHS:
        digest.update(path.encode()); digest.update(b"\0")
        digest.update(hashlib.sha256((root / path).read_bytes()).digest())
    return digest.hexdigest()


def _validate_source_inventory(root: Path) -> None:
    if tuple(sorted(SOURCE_PATHS)) != SOURCE_PATHS or len(set(SOURCE_PATHS)) != len(SOURCE_PATHS):
        raise ValidationFailure("V134 source inventory order or uniqueness drift")
    for path in SOURCE_PATHS:
        pure = PurePosixPath(path)
        if not path or "\\" in path or pure.is_absolute() or ".." in pure.parts or str(pure) != path or not (root / path).is_file():
            raise ValidationFailure(f"V134 source path is invalid: {path}")


def _normative_projection() -> str:
    return "\n".join((
        "schema=tetra.v1.native-source-capture-mrustc-vcs-identity-repair-authority-successor.v1",
        "decision=ADR-NATIVE-SOURCE-CAPTURE-MRUSTC-VCS-IDENTITY-REPAIR-AUTHORITY-SUCCESSOR-V1",
        "status=ACTIVE_NORMATIVE_SUCCESSOR", "owner=V1-100",
        f"predecessor_manifest={V133_POINTER}", f"predecessor_sha256={V133_POINTER_SHA256}",
        f"predecessor_source_commit={V133_SOURCE_COMMIT}", f"root_phase={SOURCE_PHASE_ID}",
        f"next_ready_phase={NEXT_READY_PHASE}", "readiness=WAITING_EXTERNAL_CAPABILITY",
        f"capability={CAPABILITY_ID}", "site_count=2", "site_profiles=HOST_I,HOST_A",
        "capture_argv_profile=FD_3_4_5_TO_6_7_8", "verify_argv_profile=FD_3_THROUGH_11",
        "network_policy=DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "fixture_receipts=FORBIDDEN",
        "input_descriptor_access=SEALED_READ_ONLY_REOPEN", "output_descriptor_access=NEW_WRITE_ONLY",
        "failed_attempts=" + ",".join(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt=7bfa0c8c97562086d62876442d0d439bd2e7ae76c2f70be90b3f5e2c10e62c6c",
        "latest_failed_attempt_failure=SOURCE_SIGNATURE_INVALID:MRUSTC_VCS_IDENTITY_MISSING",
        "latest_failed_attempt_source_id=SL-MRUSTC-0_12_0",
        "latest_failed_attempt_network=STARTED", "latest_failed_attempt_receipt=CONSUMED",
        "latest_failed_attempt_response_set=EMPTY", "latest_failed_attempt_cas=EMPTY",
        f"native_authority={NATIVE_AUTHORITY_PATH}", f"native_authority_sha256={NATIVE_AUTHORITY_SHA256}",
        "recovery_receipt=FRESH_EXTERNAL_RECEIPT_REQUIRED",
        "distinct_lease_attempt_independence_domains=REQUIRED",
        f"recipe={RECIPE_PATH}", f"recipe_sha256={RECIPE_SHA256}", f"recipe_id={RECIPE_ID}",
        f"command_registry={REGISTRY_PATH}", f"command_registry_sha256={REGISTRY_SHA256}",
        f"command_registry_id={REGISTRY_ID}", f"destination_set_sha256={DESTINATION_SET_SHA256}",
        f"repair_diagnostic={MRUSTC_DIAGNOSTIC_PATH}",
        "repair_diagnostic_sha256=71ad9eb8a296f519088e50df7881a67c4a53c24ad9d9987fcbdbc844b2d5fdf7",
        "repair_diagnostic_evidence_class=REPAIR_DIAGNOSIS_ONLY",
        "acquisition_identity_change=MRUSTC_PEELED_COMMIT_AND_TREE_ONLY",
        "mrustc_peeled_commit=2d14b09a7e75166bec4413f48f61e3b3cd4de8ca",
        "mrustc_tree=7a2135bf0768053832312e17c2568005f61d9dec",
        "pair_verifier_active_authority=V32", "pair_verifier_v28_v31=HISTORICAL_REPLAY",
        "terminal_acceptance_policy=UNCHANGED_FAIL_CLOSED",
        f"http_user_agent={SOURCE_CAPTURE_USER_AGENT}", "http_user_agent_scope=EVERY_HTTPS_GET",
        "accept_encoding=identity", "source_locator_change=NONE", "redirect_change=NONE",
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
        "# Native source capture MRustC VCS-identity repair authority successor\n\n"
        "V134 preserves immutable V133 and all sixteen consumed HOST_I attempts.\n"
        "The V133 attempt failed closed because the MRustC row omitted peeled_commit and tree.\n"
        "Its response set and CAS stayed empty. The receipt is consumed and no retry is permitted.\n"
        "An existing local Git object database rehashed the exact selected commit and tree.\n"
        "No network access was used.\n"
        "V134 selects Native V32. Recipe V18 changes only the MRustC peeled commit and tree.\n"
        "Every V31 source URL, redirect, size, digest, authentication object, HTTP header,\n"
        "signature policy, terminal rule, derivation rule, and executable topology remains unchanged.\n"
        "The independent pair verifier now selects V32 and retains V28 through V31 for historical replay.\n"
        "Command registry V17 advances only capture and pair verification to the recipe V18 schema role.\n"
        "A fresh external receipt is mandatory for the corrected HOST_I generation.\n"
        "The network policy is direct anonymous HTTPS with no proxy, credential, repository mount,\n"
        "ambient trust store, or retry.\n"
        "The two site receipts must bind distinct lease, attempt, and independence-domain identities.\n"
        "V1-000A evidence waits for the two external site receipts. No fixture is promotion evidence.\n"
        "No external publication is authorized.\n\n"
        "<!-- BEGIN TETRA_V1_MRUSTC_VCS_IDENTITY_AUTHORITY_SUCCESSOR_V1 -->\n```text\n"
        + _normative_projection()
        + "```\n<!-- END TETRA_V1_MRUSTC_VCS_IDENTITY_AUTHORITY_SUCCESSOR_V1 -->\n\n"
        "<!-- BEGIN TETRA_V1_MRUSTC_VCS_IDENTITY_REPAIR_ROWS_V1 -->\n```text\n"
        + _repair_rows_projection()
        + "```\n<!-- END TETRA_V1_MRUSTC_VCS_IDENTITY_REPAIR_ROWS_V1 -->\n"
    )

def write_contract_sources(root: Path) -> dict[str, Any]:
    path = root / SUCCESSOR_PATH
    path.write_text(_decision_text(), encoding="utf-8")
    return {"mode": "write-contracts", "path": SUCCESSOR_PATH}


def validate_authority_successor(root: Path, payload: str | None = None) -> None:
    _validate_source_inventory(root)
    if _repair_rows_digest() != REPAIR_ROWS_SHA256 or _path_set_digest() != SOURCE_PATH_SET_SHA256:
        raise ValidationFailure("V134 frozen source or repair digest drift")
    text = payload if payload is not None else (root / SUCCESSOR_PATH).read_text()
    if text != _decision_text():
        raise ValidationFailure("V134 decision bytes differ from renderer")


def validate_v133_snapshot(root: Path) -> None:
    global _V133_GENERATION_CACHE, _V133_GENERATION_ROOT
    root = root.resolve(strict=True)
    if hashlib.sha256((root / V133_POINTER).read_bytes()).hexdigest() != V133_POINTER_SHA256:
        raise ValidationFailure("immutable Product V133 predecessor drift")
    if _V133_GENERATION_CACHE is None or _V133_GENERATION_ROOT != root:
        generation = _V133.load_generation(root)
        _V133_GENERATION_CACHE, _V133_GENERATION_ROOT = generation, root


def load_v133_generation(root: Path) -> dict[str, Any]:
    validate_v133_snapshot(root)
    if _V133_GENERATION_CACHE is None:
        raise ValidationFailure("validated Product V133 predecessor is absent")
    return copy.deepcopy(_V133_GENERATION_CACHE)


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
        ("product-orchestration-v133", "product-orchestration-v134"),
        ("tetra.v1.roadmap.task-graph.v133", "tetra.v1.roadmap.task-graph.v134"),
        ("tetra.v1.roadmap.task-io.v133", "tetra.v1.roadmap.task-io.v134"),
        ("tetra.v1.roadmap.proof-registry.v133", "tetra.v1.roadmap.proof-registry.v134"),
        ("tetra.v1.roadmap.proof-case-manifest.v133", "tetra.v1.roadmap.proof-case-manifest.v134"),
        ("tetra.v1.roadmap.proof-cases.v133", SCOPED_SCHEMA),
        ("tetra.v1.roadmap.coverage.v133", "tetra.v1.roadmap.coverage.v134"),
        ("tetra.v1.roadmap-authority-registry.v133", "tetra.v1.roadmap-authority-registry.v134"),
        ("tetra.v1.authority-manifest.v133", "tetra.v1.authority-manifest.v134"),
    ): value = value.replace(old, new)
    return value


def _io_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["task_id"] == TASK_ID)


def _graph_task(container: dict[str, Any]) -> dict[str, Any]:
    return next(row for row in container["tasks"] if row["id"] == TASK_ID)


def _set_generation_identity(generation: dict[str, Any]) -> None:
    generation["generation"] = "product-orchestration-v134"
    generation["native_authority"] = {
        "decision_id": "TD-010F-A8-PRODUCT-CAPSULE-V32",
        "integration_state": "ACTIVE_MRUSTC_VCS_IDENTITY_REPAIR",
        "path": NATIVE_AUTHORITY_PATH,
        "sha256": NATIVE_AUTHORITY_SHA256,
    }
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v134", "task_io": "tetra.v1.roadmap.task-io.v134",
        "capabilities": "tetra.v1.external-capabilities.v131", "evidence": "tetra.v1.roadmap.evidence-contracts.v131",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v134", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v134",
        "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v131",
    }
    for key, schema in schemas.items(): generation[key].update({"schema": schema, "generation": "product-orchestration-v134"})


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
        if command["argv"] != old: raise ValidationFailure(f"V134 predecessor {command_id} drift")
        command["argv"], command["environment_refs"] = copy.deepcopy(new), environment
    task["evidence_requirements"] = [
        "The HOST_I V32-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The HOST_A V32-authorized source tree contains the exact real capability receipt, fd-only capture receipt, response set, execution binding and descriptor-confined CAS.",
        "The two capability receipts have distinct lease, attempt and independence-domain identities and bind recipe V18, command registry V17, the exact V32 destination set, no-proxy network policy and credential/repository absence proofs.",
        "The sixteen preserved HOST_I failures include the V132 SourceForge HTTP 403 and V133 incomplete MRustC VCS identity; every receipt is permanently consumed and no same-generation retry occurred.",
        "The receipt-free repair diagnostics remain repair input only and are not qualification or promotion evidence.",
        "Recipe V18 changes only the MRustC peeled_commit and tree and preserves every other V31 literal source row, authentication mode, locator, redirect, derivation rule and executable topology row.",
        "The MRustC peeled commit equals the selected direct commit and its exact tree is 7a2135bf0768053832312e17c2568005f61d9dec.",
        "Every producer HTTPS GET sends the exact User-Agent Tetra-Native-Source-Capture/1.0 and Accept-Encoding identity.",
        "The terminal identity acceptance policy remains fail-closed and unchanged.",
        "Generic post-expiry signatures remain forbidden; the exact GMP, MPC and Binutils exceptions remain unchanged.",
        "Generic OpenPGP SHA-1 remains forbidden; the exact GCC exception remains unchanged.",
        "Command registry V17 advances only capture and pair-verification recipe schema roles from V17 to V18 and preserves all other executable rows.",
        "The independent pair verifier selects V32 and accepts V28 through V31 only as historical replay authorities.",
        "The smart-HTTP observer still drains the unread suffix through the same byte counter and SHA-256 under the 64 GiB limit before close.",
        "The launcher passes sealed recipe, CA and keyring inputs through read-only descriptors and creates every producer and verifier output through a new write-only descriptor.",
        "The independent fd3-through-fd11 verifier publishes the exact final source lock only after both candidate locks and CAS roots agree.",
        "No consumed receipt, same-generation retry, fixture, query disclosure, proxy, credential, repository mount, ambient trust root, second DNS resolution or retry is promotion evidence.",
    ]
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != OLD_FOCUSED or "manifest-bound launcher" not in detail["implement"][2]:
        raise ValidationFailure("V134 predecessor V1-000A authored route drift")
    detail["focused"] = copy.deepcopy(FOCUSED)
    for path in (
        RUNNER_PATH, RUNNER_TEST_PATH, V119_FAILURE_PATH, V120_FAILURE_PATH,
        V121_FAILURE_PATH, V122_FAILURE_PATH, V123_FAILURE_PATH, V124_FAILURE_PATH,
        V125_FAILURE_PATH, V126_FAILURE_PATH, V127_FAILURE_PATH, V128_FAILURE_PATH,
        V129_FAILURE_PATH, V130_FAILURE_PATH, V131_FAILURE_PATH, V132_FAILURE_PATH,
        V133_FAILURE_PATH, REDIRECT_DIAGNOSTIC_PATH,
        GLIBC_DIAGNOSTIC_PATH, GNU_DIAGNOSTIC_PATH, GCC_DIAGNOSTIC_PATH,
        AUTHORITY_DIAGNOSTIC_PATH, BINUTILS_DIAGNOSTIC_PATH,
        CERTIFY_ONLY_DIAGNOSTIC_PATH, EXPIRED_PRIMARY_DIAGNOSTIC_PATH,
        HTTP_TERMINAL_DIAGNOSTIC_PATH, HTTP_USER_AGENT_DIAGNOSTIC_PATH,
        MRUSTC_DIAGNOSTIC_PATH,
        NATIVE_AUTHORITY_PATH, RECIPE_PATH, REGISTRY_PATH,
        "scripts/release/v1_0/native_toolchain_v25_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v26_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v27_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v28_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v29_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v30_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v31_source_capture.py",
        "scripts/release/v1_0/native_toolchain_v32_source_capture.py",
        "tools/scriptstest/release_v10/native_toolchain_v25_gcc_legacy_signature_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v26_openpgp_authority_scope_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v27_primary_authority_subkey_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v28_certify_only_primary_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v29_gnu_expired_primary_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v30_http_terminal_diagnostic_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v31_http_user_agent_successor_test.py",
        "tools/scriptstest/release_v10/native_toolchain_v32_mrustc_vcs_identity_successor_test.py",
        "tools/cmd/capture-native-bootstrap-sources/main.go",
        "tools/cmd/capture-native-bootstrap-sources/main_test.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture.go",
        "tools/cmd/capture-native-bootstrap-sources/gitcapture_test.go",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem",
    ):
        marker = "G:" + path
        if marker not in detail["files"]: detail["files"].append(marker)
    detail["implement"][2] = (
        "Consume only WK-EXE-06's authenticated BootstrapTrustBundleV2, the exact V32 recipe V18, command registry V17 and destination set, and the Native V32 MRustC VCS-identity repair. "
        "Acquire two real current CAP-NATIVE-SOURCE-CAPTURE-V1 receipts for HOST_I and HOST_A with distinct lease, attempt and independence-domain identities. "
        "Use direct anonymous HTTPS with no proxy. Bind the exact MRustC commit and tree and preserve every other V31 source, authentication, derivation and executable identity. Keep the exact GMP, MPC, Binutils and GCC signature policies unchanged. "
        "Send User-Agent: Tetra-Native-Source-Capture/1.0 and Accept-Encoding: identity on every producer HTTPS GET. "
        "Keep terminal acceptance fail-closed. The manifest-bound launcher verifies the receipts and frozen CA/keyring bytes, reopens sealed recipe/CA/keyring fds 3/4/5 read-only, passes the empty CAS directory on fd 6, and creates the receipt/response outputs on write-only fds 7/8. "
        "After both site trees exist, invoke the V32 independent verifier with exact input fds 3 through 7 and output fds 8 through 11. Publish the final source lock only after candidate-lock and CAS equality succeeds."
    )
    detail["forbidden"] = (
        "Do not reuse any consumed HOST_I receipt. Do not change recipe V18 or registry V17. Do not change the frozen MRustC commit or tree, exact user agent, source locator, redirect, terminal acceptance rule, size, hash, authentication object, derivation, signature policy or executable topology. "
        "Do not include a terminal query, user information or credential in a failure diagnostic. Do not use a fixture receipt, proxy, credential helper, repository mount, ambient trust store, mutable ref, second DNS lookup, inferred URL, retry, package script, shell extractor or compiler-produced source byte. "
        "Do not accept producer PASS text or publish externally."
    )
    detail["done"] = (
        "Both real independent site trees bind exact V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32 fd-only capture objects, recipe V18, command registry V17, the frozen MRustC VCS identity, exact HTTP user agent, query-free bounded terminal diagnostics, exact preserved OpenPGP exceptions, capability receipts, read-only sealed inputs, new write-only outputs and immutable CAS roots. "
        "The independent pair verifier publishes one source lock only after full semantic agreement. Every negative remains fail-closed."
    )


def _repair_capability(generation: dict[str, Any]) -> None:
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if "no proxy" not in capability["dispatch_requirement"] or capability["kind"] != "two-site-fd-only-literal-source-capture":
        raise ValidationFailure("V134 predecessor source-capture capability drift")
    capability.update({
        "kind": "two-site-fd-only-literal-source-capture",
        "dispatch_requirement": (
            "exactly two real current non-fixture site receipts for HOST_I and HOST_A; distinct lease, attempt and independence-domain identities; direct anonymous HTTPS with no proxy, credential, repository mount, ambient trust store or retry; exact V32 recipe V18, command registry V17 and destination set; exact MRustC commit and tree with every other V31 acquisition and authentication identity unchanged; exact User-Agent Tetra-Native-Source-Capture/1.0 and Accept-Encoding identity on every HTTPS GET; query-free bounded HTTP terminal failure context; frozen CA and Debian keyring bindings; one DNS resolution and only recipe-listed redirects, hosts, paths, queries, sizes, hashes and authentication objects"
        ),
        "freshness": "one unexpired single-attempt receipt and one capture generation per site; a failed authority generation consumes its receipt and recovery requires a successor plus fresh receipt; no retry or receipt replay",
        "profile_input": "TD-010F-A8-PRODUCT-CAPSULE-V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32 fd-only recipe V18, command-registry V17, frozen MRustC commit and tree, exact HTTP user agent and query-free terminal diagnostic preimage",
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
        ],
    })

def _scoped_proof_cases(generation: dict[str, Any]) -> dict[str, Any]:
    manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    return {
        "schema": SCOPED_SCHEMA, "product_task_count": 1, "bootstrap_task_count": 0,
        "unified_task_count": 1, "expanded_case_count": len(manifest["cases"]),
        "generation": "product-orchestration-v134", "task_case_manifests": [copy.deepcopy(manifest)],
    }


def _invalidated_phases(nodes: list[dict[str, Any]], edges: list[dict[str, Any]], order: list[str]) -> list[str]:
    invalidated: set[str] = set()
    for source in SOURCE_PHASE_IDS: invalidated.update(_DESCENDANTS(nodes, edges, order, source))
    return [phase for phase in order if phase in invalidated]


def _successor_invalidation(root: Path, invalidated: list[str]) -> dict[str, Any]:
    return {
        "successor_id": "NATIVE_SOURCE_CAPTURE_MRUSTC_VCS_IDENTITY_REPAIR_AUTHORITY_SUCCESSOR_V1", "owner_task_id": "V1-100",
        "source_phase_id": SOURCE_PHASE_ID, "source_phase_ids": list(SOURCE_PHASE_IDS), "next_ready_phase_id": NEXT_READY_PHASE,
        "reason": "V1_000A_MRUSTC_VCS_IDENTITY_INCOMPLETE",
        "observed_failure_codes": ["SEALED_INPUT_ACCESS_INVALID", "SOURCE_SIGNATURE_INVALID", "SOURCE_ARTIFACT_SIZE_MISMATCH"],
        "failed_attempt_ids": copy.deepcopy(CONSUMED_ATTEMPT_IDS),
        "latest_failed_capture_attempt_id": "7bfa0c8c97562086d62876442d0d439bd2e7ae76c2f70be90b3f5e2c10e62c6c",
        "latest_failed_attempt_network_started": True, "latest_failed_attempt_response_set_state": "EMPTY",
        "latest_failed_attempt_cas_state": "EMPTY", "latest_failed_attempt_vcs_identity_state": "MRUSTC_PEELED_COMMIT_AND_TREE_EMPTY",
        "failed_attempt_receipt_state": "ALL_SIXTEEN_CONSUMED", "mismatched_task_ids": [TASK_ID],
        "mismatched_command_ids": [],
        "mismatched_output_locators": ["docs/release/v1_0/native-bootstrap-source-lock.v2.json", INTEL_OUTPUT, AMD_OUTPUT],
        "decision_successor_path": SUCCESSOR_PATH, "predecessor_source_commit": V133_SOURCE_COMMIT,
        "predecessor_authority_sha256": V133_POINTER_SHA256, "source_binding_count": len(SOURCE_PATHS),
        "source_path_set_sha256": _path_set_digest(), "source_content_set_sha256": _source_content_set_digest(root),
        "capture_command_change": "V32_RECIPE_V18_REGISTRY_V17_DESTINATION_SET_AND_OUTPUT_ROOTS",
        "producer_change": "MRUSTC_PEELED_COMMIT_AND_TREE_BOUND_WITH_UNCHANGED_HTTP_AND_ACCEPTANCE",
        "input_descriptor_change": "UNCHANGED_SEALED_READ_ONLY_REOPEN",
        "output_descriptor_change": "UNCHANGED_NEW_WRITE_ONLY",
        "capability_profile_change": "V32_MRUSTC_VCS_IDENTITY_REPAIR_WITH_FRESH_RECEIPT_REQUIRED_AFTER_FAILED_AUTHORITY_GENERATION",
        "pair_verifier_change": "V32_ACTIVE_WITH_V28_THROUGH_V31_HISTORICAL_REPLAY",
        "pair_independence_change": "UNCHANGED_DISTINCT_LEASE_ATTEMPT_AND_INDEPENDENCE_DOMAIN",
        "repaired_authority_locators": list(OUTPUT_ORDER),
        "repaired_contract_fields": ["mrustc_peeled_commit", "mrustc_tree", "pair_verifier_active_authority", "recipe_registry_destination_identity", "source_capture_output_roots", "failed_attempt_evidence", "consumed_receipt_recovery", "native_authority", "v1_000a_evidence_requirements", "transition_waiting_external_capability"],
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
        HTTP_TERMINAL_DIAGNOSTIC_PATH: "42308bd4e018757006a796ad9278e942ecf54fbbce638d63ecf6b99b0d207cc0",
        HTTP_USER_AGENT_DIAGNOSTIC_PATH: "bc1a8faa3b9797531838efbc2becee03de1cfa3db3229838f424a84ae634b555",
        MRUSTC_DIAGNOSTIC_PATH: "71ad9eb8a296f519088e50df7881a67c4a53c24ad9d9987fcbdbc844b2d5fdf7",
        "tools/roadmapexec/capsule/ca/ca-bundle.pem": "d008b552aa3f17669946adec8aea3e2cec421f6daed602561cd56a28992f6aa5",
    }
    for path, digest in expected.items():
        if hashlib.sha256((root / path).read_bytes()).hexdigest() != digest:
            raise ValidationFailure(f"V134 frozen capture source drift: {path}")
    runner = (root / RUNNER_PATH).read_text()
    for fragment in (
        "DIRECT_ANONYMOUS_HTTPS_NO_PROXY_V1", "native-bootstrap-recipe.v18.json",
        RECIPE_SHA256, REGISTRY_ID, DESTINATION_SET_SHA256, INTEL_OUTPUT, AMD_OUTPUT,
        "--recipe-fd=3", "--response-set-fd=8", "--intel-receipt-fd=3", "--receipt-fd=11",
        "SOURCE_CAPTURE_SITES_NOT_INDEPENDENT", "syscall.O_RDONLY|syscall.O_CLOEXEC", "newWriteOnlyOutput",
    ):
        if fragment not in runner:
            raise ValidationFailure(f"V134 launcher semantics drift: {fragment}")
    producer = (root / "tools/cmd/capture-native-bootstrap-sources/main.go").read_text()
    producer_test = (root / "tools/cmd/capture-native-bootstrap-sources/main_test.go").read_text()
    for fragment in (
        "contract.ValidateExecutableRecipeV18", "allowLegacyGCCSHA1Signature",
        "allowExactBinutilsPostExpirySubkey", "allowExactGNULegacyPostExpiryPrimary",
        GNU_EXPIRED_PRIMARY_AUTHENTICATION_MODE, "httpTerminalIdentityMismatchError",
        'sourceCaptureUserAgent = "Tetra-Native-Source-Capture/1.0"',
        'request.Header.Set("User-Agent", sourceCaptureUserAgent)',
    ):
        if fragment not in producer:
            raise ValidationFailure(f"V134 producer semantic drift: {fragment}")
    if producer.count("applySourceCaptureHTTPHeaders(request)") != 3:
        raise ValidationFailure("V134 exact user-agent scope drift")
    for fragment in (
        "TestParseActiveCurrentNativeV32Recipe",
        "TestApplySourceCaptureHTTPHeadersUsesExactUserAgent",
        "TestHTTPTerminalIdentityMismatchErrorBindsContextWithoutQuery",
        "TestGNULegacyPostExpiryPrimaryPolicyIsExact",
        "TestBinutilsPostExpirySubkeyPolicyIsExact",
        "TestLegacyGCCSHA1PolicyIsExact",
    ):
        if fragment not in producer_test:
            raise ValidationFailure(f"V134 producer regression test drift: {fragment}")
    verifier = (root / "tools/internal/nativebootstrapverify/verify.go").read_text()
    verifier_test = (root / "tools/internal/nativebootstrapverify/verify_test.go").read_text()
    for fragment in (
        'activeDecisionID = "TD-010F-A8-PRODUCT-CAPSULE-V32"',
        "contract.ValidateExecutableRecipeV18", "native-bootstrap-recipe.v17.schema.json",
    ):
        if fragment not in verifier:
            raise ValidationFailure(f"V134 pair verifier semantic drift: {fragment}")
    for fragment in (
        "TestValidateRecipeAcceptsActiveV32Topology",
        "TestValidateRecipeAcceptsHistoricalV28ThroughV31Topologies",
    ):
        if fragment not in verifier_test:
            raise ValidationFailure(f"V134 pair verifier regression test drift: {fragment}")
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
        raise ValidationFailure("V134 V133 failed attempt evidence drift")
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
        raise ValidationFailure("V134 MRustC VCS diagnostic drift")
    recipe = json.loads((root / RECIPE_PATH).read_bytes())
    registry = json.loads((root / REGISTRY_PATH).read_bytes())
    predecessor_recipe = json.loads((root / "docs/release/v1_0/native-bootstrap-recipe.v17.json").read_bytes())
    predecessor_registry = json.loads((root / "docs/release/v1_0/native-command-source-registry.v16.json").read_bytes())
    if recipe.get("recipe_id") != RECIPE_ID or registry.get("registry_id") != REGISTRY_ID:
        raise ValidationFailure("V134 recipe or command-registry identity drift")
    changed_sources = [
        current["source_id"]
        for prior, current in zip(
            predecessor_recipe["acquisition_plan"]["literal_rows"],
            recipe["acquisition_plan"]["literal_rows"], strict=True,
        )
        if prior != current
    ]
    if changed_sources != ["SL-MRUSTC-0_12_0"]:
        raise ValidationFailure("V134 acquisition changed outside MRustC")
    mrustc = next(row for row in recipe["acquisition_plan"]["literal_rows"] if row["source_id"] == "SL-MRUSTC-0_12_0")
    if mrustc.get("vcs_ref") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca" or mrustc.get("peeled_commit") != "2d14b09a7e75166bec4413f48f61e3b3cd4de8ca" or mrustc.get("tree") != "7a2135bf0768053832312e17c2568005f61d9dec":
        raise ValidationFailure("V134 MRustC VCS identity drift")
    if recipe["acquisition_plan"]["derivation_rules"] != predecessor_recipe["acquisition_plan"]["derivation_rules"]:
        raise ValidationFailure("V134 derivation identity drift")
    for key in ("command_rows", "test_rows", "lane_rows"):
        if recipe[key] != predecessor_recipe[key]:
            raise ValidationFailure(f"V134 executable topology drift: {key}")
    changed = [
        current["ordinal"]
        for prior, current in zip(predecessor_registry["rows"], registry["rows"], strict=True)
        if prior != current
    ]
    if changed != [2, 14]:
        raise ValidationFailure("V134 command registry changed outside capture consumers")
    for ordinal in changed:
        roles = {
            item["schema_role"]
            for collection in ("inputs", "outputs")
            for item in registry["rows"][ordinal][collection]
            if item["object_kind"] == "RECIPE"
        }
        if roles != {"native-bootstrap-recipe.v18"}:
            raise ValidationFailure("V134 capture consumer recipe role drift")

def _build_generation_uncached(root: Path) -> dict[str, Any]:
    validate_authority_successor(root)
    generation = _replace(copy.deepcopy(load_v133_generation(root)))
    _set_generation_identity(generation); _repair_task_contract(generation); _repair_capability(generation)
    selector_repair = _BASE._refresh_selector_identities(generation["proof_cases"])
    if selector_repair["after"]["case_count"] != 0: raise ValidationFailure("V134 selector refresh is incomplete")
    _BASE._recompute_proof_closure(generation)
    generation["scoped_proof_cases"] = _scoped_proof_cases(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"])
    invalidated = _invalidated_phases(nodes, edges, order)
    generation["invalidation"] = {
        "schema": "tetra.v1.invalidation-graph.v135", "generation": "product-orchestration-v134",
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
        "predecessor_authority_sha256": V133_POINTER_SHA256, "prior_bootstrap_trust_reusable": True,
        "prior_product_implementation_reusable_outside_invalidation": True, "prior_product_evidence_reusable": False,
    })
    generation["transition_policy"] = transition
    return generation


def _build_generation(root: Path) -> dict[str, Any]:
    global _V134_GENERATION_CACHE, _V134_GENERATION_ROOT
    root = root.resolve(strict=True)
    if _V134_GENERATION_CACHE is None or _V134_GENERATION_ROOT != root:
        _V134_GENERATION_CACHE, _V134_GENERATION_ROOT = _build_generation_uncached(root), root
    return copy.deepcopy(_V134_GENERATION_CACHE)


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
        if commands[command_id]["argv"] != argv: raise ValidationFailure(f"V134 {command_id} repair drift")
    if commands["V1-000A.tdd.1"]["environment_refs"] != ["TETRA_DEBIAN_KEYRING", "TETRA_INTEL_CAPABILITY_RECEIPT"] or commands["V1-000A.tdd.2"]["environment_refs"] != ["TETRA_AMD_CAPABILITY_RECEIPT", "TETRA_DEBIAN_KEYRING"] or commands["V1-000A.tdd.3"]["environment_refs"]:
        raise ValidationFailure("V134 capture environment binding drift")
    detail = _graph_task(generation["task_graph"])["authored_task_detail"]
    if detail["focused"] != FOCUSED or "any consumed HOST_I receipt" not in detail["forbidden"] or "V9/V18/V19/V20/V21/V22/V23/V24/V25/V26/V27/V28/V29/V30/V31/V32" not in detail["done"]:
        raise ValidationFailure("V134 V1-000A task detail drift")
    capability = next(row for row in generation["capabilities"]["capabilities"] if row["capability_id"] == CAPABILITY_ID)
    if capability["kind"] != "two-site-fd-only-literal-source-capture" or "no proxy" not in capability["dispatch_requirement"] or capability["receipt_binding"] != ["site_id", "independence_domain", "destination_set_sha256", "recipe_id", "command_registry_id", "network_policy", "credential_absence_proof", "repository_absence_proof", "single_dns_resolution"]:
        raise ValidationFailure("V134 source-capture capability repair drift")
    transition = generation["transition_policy"]
    if transition.get("authority_repair_ready_phase_id") != NEXT_READY_PHASE or transition.get("authority_repair_root_phase_ids") != list(SOURCE_PHASE_IDS) or transition.get("authority_repair_waiting_external_capability_ids") != [CAPABILITY_ID] or transition.get("authority_repair_consumed_attempt_ids") != CONSUMED_ATTEMPT_IDS or transition.get("authority_repair_fresh_receipt_required") is not True:
        raise ValidationFailure("V134 transition readiness drift")
    _validate_source_semantics(root)


def _validate_proof_closure(generation: dict[str, Any]) -> None:
    selector_issues = _BASE._selector_identity_issues(generation)
    if selector_issues: raise ValidationFailure("V134 selector identity mismatch: " + ", ".join(selector_issues[:8]))
    mismatches = _BASE._proof_ref_mismatches(generation)
    if mismatches: raise ValidationFailure("V134 proof-reference closure mismatch: " + ", ".join(sorted(set(mismatches))))
    recomputed = copy.deepcopy(generation); _BASE._recompute_proof_closure(recomputed)
    for key in ("proof_modules", "proof_cases", "task_io", "evidence"):
        if recomputed[key] != generation[key]: raise ValidationFailure(f"V134 {key} digest closure drift")
    predecessor = load_v133_generation(ROOT)
    if generation["proof_cases"]["expanded_case_count"] != predecessor["proof_cases"]["expanded_case_count"]:
        raise ValidationFailure("V134 proof-case cardinality drift")


def validate_generation(root: Path, generation: dict[str, Any]) -> None:
    validate_v133_snapshot(root)
    if generation.get("generation") != "product-orchestration-v134": raise ValidationFailure("V134 generation identity mismatch")
    schemas = {
        "task_graph": "tetra.v1.roadmap.task-graph.v134", "task_io": "tetra.v1.roadmap.task-io.v134",
        "capabilities": "tetra.v1.external-capabilities.v131", "evidence": "tetra.v1.roadmap.evidence-contracts.v131",
        "proof_modules": "tetra.v1.roadmap.proof-registry.v134", "proof_cases": GLOBAL_SCHEMA,
        "coverage": "tetra.v1.roadmap.coverage.v134", "local_output_catalog": "tetra.v1.roadmap.local-output-contract-catalog.v131",
    }
    for key, schema in schemas.items():
        if generation[key].get("schema") != schema or generation[key].get("generation") != "product-orchestration-v134":
            raise ValidationFailure(f"V134 {key} identity mismatch")
    _validate_repair(root, generation); _validate_proof_closure(generation)
    nodes, edges, order = _PHASE_PROJECTION(generation["task_graph"]); invalidated = _invalidated_phases(nodes, edges, order)
    invalidation = generation["invalidation"]
    if invalidation.get("schema") != "tetra.v1.invalidation-graph.v135" or invalidation.get("phase_nodes") != nodes or invalidation.get("phase_edges") != edges or invalidation.get("phase_topological_order") != order or invalidation.get("authority_successor_invalidation") != _successor_invalidation(root, invalidated):
        raise ValidationFailure("V134 invalidation closure mismatch")
    scoped = generation["scoped_proof_cases"]
    scoped_manifest = next(row for row in generation["proof_cases"]["task_case_manifests"] if row["task_id"] == "V1-023I")
    if scoped.get("schema") != SCOPED_SCHEMA or scoped.get("generation") != "product-orchestration-v134" or scoped.get("task_case_manifests") != [scoped_manifest]:
        raise ValidationFailure("V134 scoped proof registry drift")
    if generation != _build_generation(root): raise ValidationFailure("V134 generation differs from exact successor")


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
        "# Tetra v1 Product Orchestration V134 native source capture MRustC VCS-identity repair\n\n"
        "V134 preserves immutable V133 and all sixteen consumed HOST_I attempts.\n"
        "The V133 attempt failed closed because the MRustC row omitted peeled_commit and tree.\n"
        "Native V32 binds the exact MRustC commit and tree and preserves every other V31 acquisition\n"
        "and authentication identity.\n"
        "Recipe V18 and command registry V17 advance only the corrected authority identities.\n"
        "The independent pair verifier selects V32 and retains V28 through V31 for historical replay.\n"
        "The V133 receipt is consumed and no retry is permitted.\n"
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
        "schema": "tetra.v1.roadmap-authority-registry.v134", "generation": "product-orchestration-v134", "active_pointer": ACTIVE_POINTER,
        "entries": [{"path": path, "kind": "FILE", "authority_class": "GENERATION_POINTER" if path == ACTIVE_POINTER else "CONTENT_AUTHORITY"} for path in registry_paths],
    }, canonical=True)
    output_rows = [{"task_id": row["task_id"], "locator": row["locator"], "availability_phase": row["availability_phase"], "owner": row["task_id"]} for row in generation["local_output_catalog"]["rows"]]
    values[OUTPUT_ORDER[10]] = _json_bytes({"schema": "tetra.v1.roadmap.output-content-registry.v131", "generation": "product-orchestration-v134", "rows": output_rows, "row_count": len(output_rows)}, canonical=True)
    values[OUTPUT_ORDER[12]] = _appendix().encode(); values[SCOPED_PROOF_CASES_PATH] = _json_bytes(generation["scoped_proof_cases"], canonical=True)
    source_rows = [{"path": path, "bytes_u64": str((root / path).stat().st_size), "sha256": hashlib.sha256((root / path).read_bytes()).hexdigest()} for path in SOURCE_PATHS]
    closure_paths = [*OUTPUT_ORDER[:11], OUTPUT_ORDER[12], OUTPUT_ORDER[13]]
    closure_members = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in closure_paths]
    values[OUTPUT_ORDER[11]] = _json_bytes({"schema": "tetra.v1.roadmap.generation-closure.v130", "generation": "product-orchestration-v134", "members": closure_members, "member_count": len(closure_members), "source_rows": source_rows, "source_row_count": len(source_rows)}, canonical=True)
    content_rows = [{"path": path, "bytes_u64": str(len(values[path])), "sha256": hashlib.sha256(values[path]).hexdigest()} for path in OUTPUT_ORDER[:-1]]
    generation_digest = hashlib.sha256(b"tetra-product-orchestration-v134\0" + b"".join(bytes.fromhex(row["sha256"]) for row in [*content_rows, *source_rows])).hexdigest()
    values[ACTIVE_POINTER] = _json_bytes({
        "schema": "tetra.v1.authority-manifest.v134", "manifest_version": 134, "generation": "product-orchestration-v134", "active": True,
        "predecessor": {"path": V133_POINTER, "sha256": V133_POINTER_SHA256, "state": "IMMUTABLE_REPLAY_INPUT"},
        "native_authority": generation["native_authority"], "content_rows": content_rows, "content_row_count": len(content_rows),
        "source_rows": source_rows, "source_row_count": len(source_rows), "generation_sha256": generation_digest,
        "pointer_publish_policy": "ACTIVE_MANIFEST_REPLACED_LAST", "transition_policy": generation["transition_policy"], "promotion_policy": generation["promotion_policy"],
    }, canonical=True)
    return {path: values[path] for path in OUTPUT_ORDER}


def _validate_output_bytes(root: Path, outputs: dict[str, bytes]) -> None:
    if tuple(outputs) != OUTPUT_ORDER: raise ValidationFailure("partial or reordered V134 generation")
    for path, payload in outputs.items():
        if path == OUTPUT_ORDER[12]: continue
        value = json.loads(payload)
        if payload != _json_bytes(value, canonical=True): raise ValidationFailure(f"noncanonical V134 JSON member: {path}")
    manifest = json.loads(outputs[ACTIVE_POINTER])
    for path, row in zip(OUTPUT_ORDER[:-1], manifest["content_rows"], strict=True):
        if row != {"path": path, "bytes_u64": str(len(outputs[path])), "sha256": hashlib.sha256(outputs[path]).hexdigest()}:
            raise ValidationFailure(f"mixed or stale V134 member: {path}")
    for path, row in zip(SOURCE_PATHS, manifest["source_rows"], strict=True):
        payload = (root / path).read_bytes()
        if row != {"path": path, "bytes_u64": str(len(payload)), "sha256": hashlib.sha256(payload).hexdigest()}:
            raise ValidationFailure(f"V134 renderer source binding drift: {path}")


def run(root: Path, *, write: bool) -> dict[str, Any]:
    root = root.resolve(strict=True); outputs = _render_outputs(root); _validate_output_bytes(root, outputs)
    output_count = len(outputs); generation_sha256 = json.loads(outputs[ACTIVE_POINTER])["generation_sha256"]
    if not write:
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("authoritative V134 successor differs: " + ", ".join(stale))
        del outputs; gc.collect(); generation = load_generation(root); validate_generation(root, generation); readiness_report(root, generation)
        return {"mode": "check", "status": "current", "output_count": output_count}
    journal = root / JOURNAL
    if journal.exists(): raise ValidationFailure("pending V134 transaction requires manual audit")
    stage = Path(tempfile.mkdtemp(prefix=".product-orchestration-v134-stage-", dir=root)); backups = stage / "backups"; backups.mkdir(); published: list[str] = []
    try:
        for path, data in outputs.items():
            target = stage / "outputs" / path; target.parent.mkdir(parents=True, exist_ok=True); target.write_bytes(data)
        journal.write_bytes(_json_bytes({"schema": "tetra.v1.product-orchestration-transaction.v1", "state": "PREPARED", "output_order": list(OUTPUT_ORDER), "active_pointer": ACTIVE_POINTER}, canonical=True))
        for index, path in enumerate(OUTPUT_ORDER):
            destination = root / path
            if destination.exists(): shutil.copyfile(destination, backups / str(index))
            destination.parent.mkdir(parents=True, exist_ok=True); os.replace(stage / "outputs" / path, destination); published.append(path)
        stale = [path for path, data in outputs.items() if not _matches_output(root / path, data)]
        if stale: raise ValidationFailure("published V134 member differs: " + ", ".join(stale))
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
    parser = argparse.ArgumentParser(description="Product Orchestration V134 exact MRustC VCS-identity repair renderer")
    modes = parser.add_mutually_exclusive_group(); modes.add_argument("--check", action="store_true"); modes.add_argument("--write", action="store_true"); modes.add_argument("--write-contracts", action="store_true")
    options = parser.parse_args(arguments)
    try: result = write_contract_sources(ROOT) if options.write_contracts else run(ROOT, write=options.write)
    except (ValidationFailure, OSError, KeyError, StopIteration, TypeError, ValueError) as error:
        print(f"product-orchestration-v134: {error}", file=os.sys.stderr); return 1
    print(json.dumps(result, sort_keys=True)); return 0


if __name__ == "__main__": raise SystemExit(main())
